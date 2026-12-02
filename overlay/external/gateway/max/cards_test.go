//go:build gateway || gateway.max

package max

// A tool that gets stuck repeating one call used to fill the chat with
// identical cards, and a card posted into the chat left no line in the journal
// at all - so a wall of "browser" cards looked like an empty log (02.12.2026).
// These tests hold the three answers: one card per distinct call with a count
// of its repeats, a cap on how many cards a turn may post, and a journal line
// for every card that does go out.

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/EvilFreelancer/coddy-agent/internal/acp"
	"github.com/EvilFreelancer/coddy-agent/internal/config"
)

// ageTheCards puts the duplicate window behind: a card repeated inside those
// three seconds is the other road of one call and must still be dropped, while
// the live case that led to folding had seconds between repeats.
func ageTheCards(b *Bot) {
	b.sent.mu.Lock()
	for k := range b.sent.last {
		b.sent.last[k] = time.Now().Add(-duplicateWindow - time.Second)
	}
	b.sent.mu.Unlock()
}

// cardTurn is a bot with a sender into one direct chat, and the server that
// records what the turn posted.
func cardTurn(t *testing.T, f *sendServer) (*Bot, *Sender, context.CancelFunc) {
	t.Helper()
	b := cardsBot(t)
	ctx, cancel := context.WithCancel(context.Background())

	return b, b.newSender(ctx, f.client(t), Target{UserID: 1}), cancel
}

func TestSender_TheSameCardIsPostedOnceAndCountsItsRepeats(t *testing.T) {
	f := newSendServer(t)
	b, s, cancel := cardTurn(t, f)
	defer cancel()

	for i := 0; i < 3; i++ {
		s.postDetails("call-1", "call-1", "browser")
		ageTheCards(b)
	}
	waitFor(t, func() bool { return len(f.sends()) >= 1 }, "the card of the first call")
	s.Flush()

	if got := len(f.sends()); got != 1 {
		t.Fatalf("cards posted: %d, want 1 - a repeated call folds, it does not repeat", got)
	}
	edits := f.editCalls()
	if len(edits) != 1 {
		t.Fatalf("edits of the card: %d, want 1", len(edits))
	}
	if !strings.Contains(edits[0].body.Text, "ещё 2 раза") {
		t.Fatalf("the card must carry the count of its repeats, got %q", edits[0].body.Text)
	}
}

func TestSender_DifferentCallsKeepTheirOwnCards(t *testing.T) {
	f := newSendServer(t)
	_, s, cancel := cardTurn(t, f)
	defer cancel()

	s.postDetails("call-1", "call-1", "browser")
	s.postDetails("call-2", "call-2", "run_command")
	s.Flush()
	waitFor(t, func() bool { return len(f.sends()) >= 2 }, "two cards of two different calls")

	if got := len(f.sends()); got < 2 {
		t.Fatalf("cards posted: %d, want 2 - folding must not merge different calls", got)
	}
	if got := len(f.editCalls()); got != 0 {
		t.Fatalf("edits: %d, want none - a card of one call is never counted", got)
	}
}

func TestSender_TheCapNamesWhatItHid(t *testing.T) {
	f := newSendServer(t)
	_, s, cancel := cardTurn(t, f)
	defer cancel()

	extra := 3
	for i := 0; i < cardCap+extra; i++ {
		id := "call-" + strconv.Itoa(i)
		s.postDetails(id, id, "tool-"+strconv.Itoa(i))
	}
	waitFor(t, func() bool { return len(f.sends()) >= cardCap }, "the cards up to the cap")
	s.Flush()
	waitFor(t, func() bool { return len(f.sends()) >= cardCap+1 }, "the line about the hidden cards")

	sends := f.sends()
	if len(sends) != cardCap+1 {
		t.Fatalf("messages posted: %d, want %d cards and one line", len(sends), cardCap+1)
	}
	last := sends[len(sends)-1].body.Text
	if !strings.Contains(last, "Ещё 3 шага") {
		t.Fatalf("the line must name how many cards were swallowed, got %q", last)
	}
}

func TestSender_EveryPostedCardIsWrittenDown(t *testing.T) {
	f := newSendServer(t)
	var buf bytes.Buffer
	cfg := &config.MaxGatewayConfig{}
	cfg.ApplyDefaults()
	b := New(cfg, nil, "",
		slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})),
		"", filepath.Join(t.TempDir(), "gateway_max_cursor"), nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := b.newSender(ctx, f.client(t), Target{UserID: 1})

	s.postDetails("call-1", "call-1", "browser")
	waitFor(t, func() bool { return strings.Contains(buf.String(), "tool call posted") },
		"the journal line about the card")

	if !strings.Contains(buf.String(), "max: tool call posted") {
		t.Fatalf("a card in the chat must leave a line in the journal, got %q", buf.String())
	}
}

// TestSender_OneCallIsOneCardEvenWhenThePlatformReportsItTwice: the platform
// reports a call twice, and the second report must rename the card in the chat
// rather than post another one above it.
func TestSender_OneCallIsOneCardEvenWhenThePlatformReportsItTwice(t *testing.T) {
	f := newSendServer(t)
	_, s, cancel := cardTurn(t, f)
	defer cancel()

	start := acp.ToolCallUpdate{ToolCallID: "call-1", Title: "browser", Status: "pending"}
	if err := s.SendSessionUpdate("sess_cards", start); err != nil {
		t.Fatalf("the report that starts the call: %v", err)
	}
	waitFor(t, func() bool { return len(f.sends()) >= 1 }, "the card of the call")

	named := acp.ToolCallUpdate{ToolCallID: "call-1", Title: "cd /srv/data", Status: "pending"}
	if err := s.SendSessionUpdate("sess_cards", named); err != nil {
		t.Fatalf("the report that names the call: %v", err)
	}
	waitFor(t, func() bool { return len(f.editCalls()) >= 1 }, "the card renamed in place")

	if got := len(f.sends()); got != 1 {
		t.Fatalf("cards posted: %d, want 1 - one call is one card", got)
	}
	edits := f.editCalls()
	if len(edits) == 0 || !strings.Contains(edits[0].body.Text, "cd /srv/data") {
		t.Fatalf("the second report must rename the card, got %v", edits)
	}
}

// TestSender_TheFoldedCardNamesWhatEachCallRan: three calls of one tool with
// three different commands fold into one card that keeps the first command and
// lists the others. A bare count would hide what actually ran, and the card
// would fall back to the tool's name (02.12.2026).
func TestSender_TheFoldedCardNamesWhatEachCallRan(t *testing.T) {
	f := newSendServer(t)
	b, s, cancel := cardTurn(t, f)
	defer cancel()

	commands := []string{"cd /srv/data", "ls -la /mnt", "tail -3 coddy.log"}
	for i, command := range commands {
		id := "c" + strconv.Itoa(i)
		if err := s.SendSessionUpdate("sess_cards", acp.ToolCallUpdate{
			ToolCallID: id, Title: "run_command",
		}); err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
		args := `{"command":"` + command + `"}`
		if err := s.SendSessionUpdate("sess_cards", acp.ToolCallStatusUpdate{
			ToolCallID: id,
			Status:     "in_progress",
			Content: []acp.ToolCallResultItem{
				{Type: "content", Content: acp.ContentBlock{Type: "text", Text: args}},
			},
		}); err != nil {
			t.Fatalf("the arguments of call %d: %v", i, err)
		}
		ageTheCards(b)
	}
	waitFor(t, func() bool { return len(f.sends()) >= 1 }, "the card of the first call")
	s.Flush()
	waitFor(t, func() bool { return len(f.editCalls()) >= 1 }, "the folded card")

	if got := len(f.sends()); got != 1 {
		t.Fatalf("cards posted: %d, want 1 - three calls of one tool are one card", got)
	}
	edits := f.editCalls()
	// The text that leaves the machine carries a zero-width space after the dot
	// of a host-like word (Client.Send, the defence against preview cards), so
	// «coddy.log» arrives as «coddy.<ZWSP>log». Compare what a reader sees.
	last := strings.ReplaceAll(edits[len(edits)-1].body.Text, "\u200b", "")
	if !strings.HasPrefix(last, "⚙️ cd /srv/data") {
		t.Fatalf("the folded card must keep the command of its first call, got %q", last)
	}
	for _, want := range []string{"ещё 2 раза", "ls -la /mnt", "tail -3 coddy.log"} {
		if !strings.Contains(last, want) {
			t.Fatalf("the folded card must name what the other calls ran: %q is missing from %q", want, last)
		}
	}
}

// TestSender_ASeriesWithoutAPauseStillCounts: three calls of one tool within
// milliseconds of each other are one card with a count. On 02.12.2026 the guard
// against the double road compared the card's text, saw «⚙️ run_command» three
// times and dropped the second and third calls as copies - the count never
// appeared. Guarded by the call's id, only a copy of the same call is dropped.
func TestSender_ASeriesWithoutAPauseStillCounts(t *testing.T) {
	f := newSendServer(t)
	b, s, cancel := cardTurn(t, f)
	defer cancel()

	commands := []string{"date", "uptime", "df -h"}
	for i, command := range commands {
		id := "burst-" + strconv.Itoa(i)
		if err := s.SendSessionUpdate("sess_cards", acp.ToolCallUpdate{
			ToolCallID: id, Title: "run_command",
		}); err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
		args := `{"command":"` + command + `"}`
		if err := s.SendSessionUpdate("sess_cards", acp.ToolCallStatusUpdate{
			ToolCallID: id,
			Status:     "in_progress",
			Content: []acp.ToolCallResultItem{
				{Type: "content", Content: acp.ContentBlock{Type: "text", Text: args}},
			},
		}); err != nil {
			t.Fatalf("the arguments of call %d: %v", i, err)
		}
		// No ageTheCards here: the live series went out 12 ms apart.
	}

	waitFor(t, func() bool { return len(f.sends()) >= 1 }, "the card of the first call")
	s.Flush()
	waitFor(t, func() bool { return len(f.editCalls()) >= 1 }, "the folded card")

	if got := len(f.sends()); got != 1 {
		t.Fatalf("cards posted: %d, want 1 - a series of calls is one card", got)
	}
	edits := f.editCalls()
	last := strings.ReplaceAll(edits[len(edits)-1].body.Text, "\u200b", "")
	if !strings.HasPrefix(last, "⚙️ date") {
		t.Fatalf("the folded card must keep the command of its first call, got %q", last)
	}
	for _, want := range []string{"ещё 2 раза", "uptime", "df -h"} {
		if !strings.Contains(last, want) {
			t.Fatalf("a series without a pause must count itself: %q is missing from %q", want, last)
		}
	}

	// Opening the card and folding it back must keep the count: it lives in the
	// stored entry now, not in the single edit that carried it to the message.
	// On 02.12.2026 the operator opened the card and the count was gone.
	token := tokenOfFirstCard(t, f)
	d, ok := b.details.get(token)
	if !ok {
		t.Fatalf("the entry of the card is gone: %q", token)
	}
	if expanded, _ := detailsView(token, d, 0); !strings.Contains(expanded, "ещё 2 раза") {
		t.Fatalf("the opened card forgot its count: %q", expanded)
	}
	if back, _ := detailsView(token, d, pageCollapsed); !strings.Contains(back, "ещё 2 раза") {
		t.Fatalf("folding the card back forgot its count: %q", back)
	}
}

// tokenOfFirstCard reads the entry token out of the button the card carries.
func tokenOfFirstCard(t *testing.T, f *sendServer) string {
	t.Helper()
	sends := f.sends()
	if len(sends) == 0 {
		t.Fatalf("no card was posted")
	}
	var attachments []struct {
		Type    string `json:"type"`
		Payload struct {
			Buttons [][]struct {
				Payload string `json:"payload"`
			} `json:"buttons"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(sends[0].body.Attachments, &attachments); err != nil {
		t.Fatalf("the card's attachments: %v", err)
	}
	for _, a := range attachments {
		if a.Type != "inline_keyboard" || len(a.Payload.Buttons) == 0 || len(a.Payload.Buttons[0]) == 0 {
			continue
		}

		return strings.TrimPrefix(a.Payload.Buttons[0][0].Payload, callbackActionDetails+":")
	}
	t.Fatalf("the card has no button to open it: %s", sends[0].body.Attachments)

	return ""
}
