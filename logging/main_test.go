package logging

import (
	"strconv"
	"testing"
	"time"
)

func TestSubscribeReplaysFullBuffer(t *testing.T) {
	const size = 200
	rb := newRingBuffer(size)
	for i := range size + 5 {
		rb.write(strconv.Itoa(i))
	}
	got := make(chan chan string, 1)
	go func() { got <- rb.subscribe() }()
	select {
	case ch := <-got:
		if len(ch) != size {
			t.Errorf("replayed %d messages, want %d", len(ch), size)
		}
		if first := <-ch; first != "5" {
			t.Errorf("first message = %q, want oldest one still buffered (5)", first)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("subscribe blocks while holding the lock, every log call would hang")
	}
}

// Shutdown runs twice when a panic unwinds main: once deferred, once from
// the recover handler.
func TestExitTwice(t *testing.T) {
	l := &CTopLogger{done: make(chan struct{})}
	l.Exit()
	l.Exit()
}
