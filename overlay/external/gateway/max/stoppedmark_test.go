//go:build gateway || gateway.max

package max

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/EvilFreelancer/coddy-agent/internal/llm"
)

// TestAFailedTurnMarksItsEnd: a turn that ends without an answer - stopped by
// the person, timed out, refused by the provider - leaves its own lines in the
// conversation all the same. The watcher has to look past them, or it takes
// them for somebody's background answer and posts each one into the chat.
//
// On 12.12.2026 the lab stand did exactly that: /stop at 22:34:02, then six
// draft lines of the stopped turn posted at 22:34:06-08, one per poll
// (chatwatch.go, postToChats). The mark used to be written on the successful
// path only.
func TestAFailedTurnMarksItsEnd(t *testing.T) {
	r := newStubRunner()
	r.failNext(errors.New("generation was interrupted before producing a response (the model had been silent for 6s)"))
	b := newTestBot(r)
	// The conversation already holds four messages when the turn ends: the
	// person's own words and the drafts the model left behind.
	b.transcript = func(string) ([]llm.Message, bool) {
		return make([]llm.Message, 4), true
	}

	if err := b.Handle(context.Background(), inboundMsg("m-stop", "нарисуй граф")); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	r.waitTurn(t)
	r.waitFailed(t)

	if len(r.sessions) == 0 {
		t.Fatal("the turn never named a session")
	}
	sessionID := r.sessions[0]

	deadline := time.Now().Add(5 * time.Second)
	for b.turnEnd.endedAgo(sessionID) < 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if b.turnEnd.endedAgo(sessionID) < 0 {
		t.Fatal("the failed turn never marked its end: the watcher would post its draft lines into the chat")
	}
	if got := b.turnEnd.floor(sessionID); got != 4 {
		t.Fatalf("the mark stands at %d messages, want 4: the watcher would start before the drafts", got)
	}
}
