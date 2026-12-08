//go:build gateway || gateway.max

package max

// Tests that hold the fixes of the cross-review of 06.12.2026: a caption and a
// card counted in the units the platform counts, an idle /stop that leaves no
// mark behind, and an outbox that says out loud when it cannot keep what it was
// given.

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDocumentCaption_CountsTheTextThatLeaves(t *testing.T) {
	// 1500 emoji are 3000 UTF-16 units, and every one of them is a rune: a rune
	// count says the caption fits and the platform refuses the message carrying
	// the file.
	caption := documentCaption("отчёт.txt", strings.Repeat("🙂", 3000))
	if got := sentUnits(caption); got > maxTextRunes {
		t.Fatalf("caption is %d units, over the %d a message takes", got, maxTextRunes)
	}
	if !strings.HasSuffix(caption, "…") {
		t.Fatalf("caption = %q, want it cut with an ellipsis", caption[len(caption)-8:])
	}
	if !strings.HasPrefix(caption, "отчёт.txt") {
		t.Fatalf("caption = %q, want the file name first", caption[:20])
	}
}

func TestDocumentCaption_LeavesAShortOneAlone(t *testing.T) {
	const written = "вот файл, посмотри"
	got := documentCaption("отчёт.txt", written)
	if !strings.Contains(got, written) {
		t.Fatalf("caption = %q, want the words as written", got)
	}
	if strings.HasSuffix(got, "…") {
		t.Fatalf("caption = %q, want no ellipsis on a short one", got)
	}
}

func TestDetailsView_CommandAndPageFitOneMessage(t *testing.T) {
	d := toolDetail{
		Title:   "run_command",
		Command: "grep -rn " + strings.Repeat("очень-длинный-шаблон ", 60),
		Body:    strings.Repeat("строка вывода вызова\n", 900),
	}
	pages := detailPages(d)
	if len(pages) < 2 {
		t.Fatalf("%d pages, want the output cut", len(pages))
	}
	for i := range pages {
		text, _ := detailsView("tok", d, i)
		if got := sentUnits(text); got > maxTextRunes {
			t.Fatalf("page %d of %d is %d units, over the %d a message takes", i+1, len(pages), got, maxTextRunes)
		}
	}
}

func TestDetailsView_KeepsTheCommandWhenThePageIsShort(t *testing.T) {
	d := toolDetail{Title: "run_command", Command: "ls -la /srv/data", Body: "всего 4 файла"}
	text, _ := detailsView("tok", d, 0)
	if !strings.Contains(text, "ls -la /srv/data") {
		t.Fatalf("view = %q, want the command in it", text)
	}
	if !strings.Contains(text, "всего 4 файла") {
		t.Fatalf("view = %q, want the output in it", text)
	}
}

func TestOutbox_CorruptFileSaysSo(t *testing.T) {
	var journal bytes.Buffer
	log := slog.New(slog.NewTextHandler(&journal, &slog.HandlerOptions{Level: slog.LevelDebug}))
	path := filepath.Join(t.TempDir(), "gateway_max_outbox.json")
	if err := os.WriteFile(path, []byte("{не json"), 0o600); err != nil {
		t.Fatalf("cannot prepare the file: %v", err)
	}

	if got := newOutboxWith(path, log).length(); got != 0 {
		t.Fatalf("outbox holds %d entries, want an empty one", got)
	}
	if !strings.Contains(journal.String(), "corrupt") {
		t.Fatalf("journal = %q, want a line about the corrupt file", journal.String())
	}
}

func TestOutbox_MissingFileStaysQuiet(t *testing.T) {
	var journal bytes.Buffer
	log := slog.New(slog.NewTextHandler(&journal, &slog.HandlerOptions{Level: slog.LevelDebug}))

	if got := newOutboxWith(filepath.Join(t.TempDir(), "нет-такого.json"), log).length(); got != 0 {
		t.Fatalf("outbox holds %d entries, want an empty one", got)
	}
	if strings.Contains(journal.String(), "level=WARN") {
		t.Fatalf("journal = %q, want no warning for a bot that never lost an answer", journal.String())
	}
}

func TestStop_IdleChatLeavesNoStopMark(t *testing.T) {
	f := newSendServer(t)
	b := testBot(t)
	b.setClient(f.client(t))
	key := stopKey(t, b)

	b.handleStop(context.Background(), inbound{chatID: 10, userID: 1}, key)

	f.waitSends(t, 1, 5*time.Second)
	if b.personStopped(key) {
		t.Fatal("a /stop in an idle chat left the chat marked as stopped, and the next real failure would say nothing")
	}
}

func TestStop_OfARunningTurnLeavesItsMark(t *testing.T) {
	f := newSendServer(t)
	b := testBot(t)
	b.setClient(f.client(t))
	key := stopKey(t, b)
	b.registerTurn(key, func() {})

	b.handleStop(context.Background(), inbound{chatID: 10, userID: 1}, key)

	f.waitSends(t, 1, 5*time.Second)
	if !b.personStopped(key) {
		t.Fatal("a stopped turn left no mark, and the core's error for it would reach the chat as a failure")
	}
}
