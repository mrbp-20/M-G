//go:build gateway || gateway.max

package max

import (
	"context"
	"testing"

	"github.com/EvilFreelancer/coddy-agent/internal/acp"
)

// wrappedSender stands for what session.Mirror hands to a mirror: the turn's own
// sender under a wrapper, so its type is no longer *Sender.
type wrappedSender struct {
	inner *Sender
}

func (w wrappedSender) SendSessionUpdate(sessionID string, update interface{}) error {
	return w.inner.SendSessionUpdate(sessionID, update)
}

func (w wrappedSender) RequestPermission(ctx context.Context, params acp.PermissionRequestParams) (*acp.PermissionResult, error) {
	return w.inner.RequestPermission(ctx, params)
}

func (w wrappedSender) RequestQuestion(ctx context.Context, params acp.QuestionRequestParams) (*acp.QuestionResult, error) {
	return w.inner.RequestQuestion(ctx, params)
}

// TestMirrorTurn_LeavesOurOwnWrappedTurnAlone is the defect of 13.12.2026 at
// 09:56: the core wraps the sender of every turn for the other surfaces
// (session.Mirror, dispatch.go), the wrapper is not a *Sender, and the mirror
// took our own turn for a stranger's - so the chat became a second road: the
// permission was asked twice and one 10 902-byte file left as two attachments.
func TestMirrorTurn_LeavesOurOwnWrappedTurnAlone(t *testing.T) {
	rec := newActionRecorder(t)
	b := newTestBot(newStubRunner())
	b.setClient(NewClient("t", WithHTTPClient(rec.srv.Client()), WithBaseURL(rec.srv.URL)))
	b.store.Bind("max:user:7", "sess-1")
	b.rememberChatID("max:user:7", 485448400)

	own := &Sender{b: b, ctx: context.Background(), target: Target{UserID: 7}, turnSession: "sess-1"}
	b.trackSender(own)
	defer b.untrackSender(own)

	got, release := b.MirrorTurn("sess-1", wrappedSender{inner: own})
	defer release()

	if _, wrapped := got.(wrappedSender); !wrapped {
		t.Fatalf("the mirror wrapped a turn this bot started: got %T, want the sender untouched", got)
	}
}

// TestMirrorTurn_TakesATurnOfAnotherSurface proves the same guard does not turn
// the mirror off: a turn of another surface is wrapped as before.
func TestMirrorTurn_TakesATurnOfAnotherSurface(t *testing.T) {
	rec := newActionRecorder(t)
	b := newTestBot(newStubRunner())
	b.setClient(NewClient("t", WithHTTPClient(rec.srv.Client()), WithBaseURL(rec.srv.URL)))
	b.store.Bind("max:user:7", "sess-1")
	b.rememberChatID("max:user:7", 485448400)

	other := &Sender{b: b, ctx: context.Background(), target: Target{UserID: 7}}
	got, release := b.MirrorTurn("sess-1", wrappedSender{inner: other})
	defer release()

	if _, wrapped := got.(*mirroredTurn); !wrapped {
		t.Fatalf("a turn of another surface was not mirrored: got %T, want *mirroredTurn", got)
	}
}
