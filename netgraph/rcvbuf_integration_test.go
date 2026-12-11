//go:build freebsd && integration

package netgraph

import (
	"errors"
	"fmt"
	"sync"
	"syscall"
	"testing"
	"time"
)

// More nodes than a default-sized (net.graph.recvspace, 20480 B) LISTNODES
// reply holds: about 72 B per node.
const manyNodes = 300

// More hooks than a default-sized LISTHOOKS reply holds: about 136 B each.
const manyHooks = 160

func TestListNodesNeedsRecvBuffer(t *testing.T) {
	needRoot(t)
	owner := openForTest(t) // the holes hang off this socket; closing it removes them
	for i := 0; i < manyNodes; i++ {
		if err := owner.MkPeer(".:", "hole", fmt.Sprintf("h%d", i), "left"); err != nil {
			t.Fatalf("mkpeer hole %d: %v", i, err)
		}
	}

	s := openForTest(t)
	if _, err := s.ListNodes(); !errors.Is(err, syscall.ENOBUFS) {
		t.Fatalf("ListNodes with %d+ nodes at the default buffer: err = %v, want ENOBUFS", manyNodes, err)
	}
	if err := s.SetRecvBuffer(1 << 20); err != nil {
		t.Fatalf("SetRecvBuffer: %v", err)
	}
	nodes, err := s.ListNodes()
	if err != nil {
		t.Fatalf("ListNodes after SetRecvBuffer: %v", err)
	}
	if len(nodes) < manyNodes {
		t.Fatalf("ListNodes returned %d nodes, want at least %d", len(nodes), manyNodes)
	}
}

func TestListHooksNeedsRecvBuffer(t *testing.T) {
	needRoot(t)
	s := openForTest(t)
	if err := s.MkPeer(".:", "hub", "hub", "h0"); err != nil {
		t.Fatalf("mkpeer hub: %v", err)
	}
	t.Cleanup(func() { _ = s.Shutdown(".:hub") })
	for i := 1; i < manyHooks; i++ {
		if err := s.MkPeer(".:hub", "hole", fmt.Sprintf("h%d", i), "left"); err != nil {
			t.Fatalf("mkpeer hole %d on hub: %v", i, err)
		}
	}

	if _, _, err := s.ListHooks(".:hub"); !errors.Is(err, syscall.ENOBUFS) {
		t.Fatalf("ListHooks with %d hooks at the default buffer: err = %v, want ENOBUFS", manyHooks, err)
	}
	if err := s.SetRecvBuffer(1 << 20); err != nil {
		t.Fatalf("SetRecvBuffer: %v", err)
	}
	_, hooks, err := s.ListHooks(".:hub")
	if err != nil {
		t.Fatalf("ListHooks after SetRecvBuffer: %v", err)
	}
	if len(hooks) != manyHooks {
		t.Fatalf("ListHooks returned %d hooks, want %d", len(hooks), manyHooks)
	}
}

func TestSetRecvBufferTooLarge(t *testing.T) {
	needRoot(t)
	s := openForTest(t)
	// Fits setsockopt's int32 but is far above kern.ipc.maxsockbuf.
	if err := s.SetRecvBuffer(1 << 30); !errors.Is(err, syscall.ENOBUFS) {
		t.Fatalf("SetRecvBuffer(1<<30) = %v, want the kernel's ENOBUFS (above kern.ipc.maxsockbuf)", err)
	}
	if _, err := s.ListTypes(); err != nil {
		t.Fatalf("ListTypes after a refused SetRecvBuffer: %v", err)
	}
}

// Run with -race: SetRecvBuffer while another goroutine is in Recv.
func TestSetRecvBufferConcurrentRecv(t *testing.T) {
	needRoot(t)
	s := openForTest(t)
	var wg sync.WaitGroup
	errc := make(chan error, 1)
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			if _, err := s.Call(".:", GenericCookie, NGM_NODEINFO, nil, 2*time.Second); err != nil {
				errc <- err
				return
			}
		}
	}()
	for i := 0; i < 50; i++ {
		if err := s.SetRecvBuffer(32768 + i*4096); err != nil {
			t.Fatalf("SetRecvBuffer: %v", err)
		}
	}
	wg.Wait()
	select {
	case err := <-errc:
		t.Fatalf("Call during SetRecvBuffer: %v", err)
	default:
	}
}
