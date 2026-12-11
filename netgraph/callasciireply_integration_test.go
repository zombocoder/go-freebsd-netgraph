//go:build freebsd && integration

package netgraph

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"
)

// ng_eiface's getifname replies without NGM_HASREPLY in its command
// number: CallAscii returns the request, CallAsciiReply the reply.
func TestCallAsciiReplyGetifname(t *testing.T) {
	needRoot(t)
	s := openForTest(t)
	if err := s.MkPeer(".:", "eiface", "e0", "ether"); err != nil {
		t.Fatalf("mkpeer eiface: %v", err)
	}
	t.Cleanup(func() { _ = s.Shutdown(".:e0") })

	m, err := s.CallAsciiReply(".:e0", "getifname", 2*time.Second)
	if err != nil {
		t.Fatalf("CallAsciiReply getifname: %v", err)
	}
	if m.Flags&NGF_RESP == 0 {
		t.Fatalf("CallAsciiReply returned flags %#x, want the reply (NGF_RESP)", m.Flags)
	}
	if !bytes.Contains(m.Arg, []byte("ngeth")) {
		t.Fatalf("getifname reply %q does not name an ngeth interface", m.Arg)
	}

	old, err := s.CallAscii(".:e0", "getifname", 2*time.Second)
	if err != nil {
		t.Fatalf("CallAscii getifname: %v", err)
	}
	if old.Flags&NGF_RESP != 0 {
		t.Fatalf("CallAscii behaviour changed: got the reply for a command without NGM_HASREPLY")
	}
	// CallAscii left its reply on the socket; the next CallAsciiReply
	// must still get its own (token matching).
	m2, err := s.CallAsciiReply(".:e0", "getifname", 2*time.Second)
	if err != nil || !bytes.Equal(m2.Arg, m.Arg) {
		t.Fatalf("CallAsciiReply after a stray reply: %v, %q (want %q)", err, m2.Arg, m.Arg)
	}
}

// For a command that does carry NGM_HASREPLY the two calls agree.
func TestCallAsciiReplyNodeinfo(t *testing.T) {
	needRoot(t)
	s := openForTest(t)
	a, err := s.CallAscii(".:", "nodeinfo", 2*time.Second)
	if err != nil {
		t.Fatalf("CallAscii nodeinfo: %v", err)
	}
	b, err := s.CallAsciiReply(".:", "nodeinfo", 2*time.Second)
	if err != nil {
		t.Fatalf("CallAsciiReply nodeinfo: %v", err)
	}
	if a.Cmd != b.Cmd || !bytes.Equal(a.Arg, b.Arg) || b.Flags&NGF_RESP == 0 {
		t.Fatalf("nodeinfo: CallAscii %+v, CallAsciiReply %+v", a, b)
	}
}

// A command that never replies: ErrTimeout within the timeout, and the
// socket still works.
func TestCallAsciiReplyTimeout(t *testing.T) {
	needRoot(t)
	s := openForTest(t)
	if err := s.MkPeer(".:", "hole", "h0", "left"); err != nil {
		t.Fatalf("mkpeer hole: %v", err)
	}
	t.Cleanup(func() { _ = s.RmHook(".:", "h0") })

	start := time.Now()
	_, err := s.CallAsciiReply(".:h0", `name { name="gongreplytest" }`, 300*time.Millisecond)
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("CallAsciiReply on a command without a reply: err = %v, want ErrTimeout", err)
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("CallAsciiReply took %v with a 300ms timeout", d)
	}
	m, err := s.CallAsciiReply(".:", "nodeinfo", 2*time.Second)
	if err != nil || m.Flags&NGF_RESP == 0 {
		t.Fatalf("socket unusable after the timeout: %v", err)
	}
	if !strings.Contains(string(m.Arg), "socket") {
		t.Fatalf("nodeinfo reply %q does not name the socket type", m.Arg)
	}
}
