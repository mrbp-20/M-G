//go:build gateway || gateway.max

package max

// A turn writes twice: what it is about to do, and what it made of it. The
// browser shows those steps as notes of their own next to the call they explain;
// MAX used to get one bubble with the steps and the closing answer glued
// together (12.12.2026, "в браузере они чётко видны, а в Максе сливаются в
// родном ответе"). These tests hold the answer the person chose: a step is a
// message of its own, the closing answer is the last one, and a group gets no
// steps at all - and still does not end in silence when the answer came before
// the last call.

import (
	"context"
	"strings"
	"testing"

	"github.com/EvilFreelancer/coddy-agent/internal/acp"
	"github.com/EvilFreelancer/coddy-agent/internal/config"
)

const stepsGroup int64 = -1000000000001

// segmentTurn is a bot and a sender into one chat, with the chats the config
// names - a group with its tools hidden among them.
func segmentTurn(t *testing.T, f *sendServer, target Target, chats ...config.GatewayChatConfig) (*Sender, context.CancelFunc) {
	t.Helper()
	b := cardsBot(t, chats...)
	ctx, cancel := context.WithCancel(context.Background())

	return b.newSender(ctx, f.client(t), target), cancel
}

func sayStep(t *testing.T, s *Sender, text string) {
	t.Helper()
	if err := s.SendSessionUpdate("sess-seg", acp.MessageChunkUpdate{
		SessionUpdate: acp.UpdateTypeAgentMessageChunk,
		Content:       acp.ContentBlock{Type: acp.ContentTypeText, Text: text},
	}); err != nil {
		t.Fatalf("chunk %q: %v", text, err)
	}
}

func sayCall(t *testing.T, s *Sender, id, title string) {
	t.Helper()
	if err := s.SendSessionUpdate("sess-seg", acp.ToolCallUpdate{ToolCallID: id, Title: title, Status: "pending"}); err != nil {
		t.Fatalf("call %q: %v", id, err)
	}
}

// segmentTexts is what the chat got, in order.
func segmentTexts(f *sendServer) []string {
	out := make([]string, 0, len(f.sends()))
	for _, c := range f.sends() {
		out = append(out, c.body.Text)
	}

	return out
}

func indexOfText(texts []string, want string) int {
	for i, text := range texts {
		if strings.Contains(text, want) {
			return i
		}
	}

	return -1
}

// TestSender_AStepOfTheTurnIsAMessageOfItsOwn: two steps and the answer arrive
// as three messages, in the order the turn wrote them.
func TestSender_AStepOfTheTurnIsAMessageOfItsOwn(t *testing.T) {
	f := newSendServer(t)
	s, cancel := segmentTurn(t, f, Target{UserID: 1})
	defer cancel()

	sayStep(t, s, "Проверю, есть ли dot.")
	sayCall(t, s, "call-1", "which dot")
	sayStep(t, s, "Нет прав sudo, попробую иначе.")
	sayCall(t, s, "call-2", "python generate.py")
	sayStep(t, s, "Готово: граф во вложении.")
	s.Flush()

	waitFor(t, func() bool { return indexOfText(segmentTexts(f), "Готово: граф во вложении.") >= 0 }, "the closing answer")

	texts := segmentTexts(f)
	first := indexOfText(texts, "Проверю, есть ли dot.")
	second := indexOfText(texts, "Нет прав sudo, попробую иначе.")
	answer := indexOfText(texts, "Готово: граф во вложении.")
	if first < 0 || second < 0 || answer < 0 {
		t.Fatalf("the turn reached the chat as %q, want the two steps and the answer", texts)
	}
	if !(first < second && second < answer) {
		t.Fatalf("order is %d, %d, %d: the steps must come before the answer", first, second, answer)
	}
	for _, text := range texts {
		if strings.Contains(text, "Проверю") && strings.Contains(text, "Готово") {
			t.Fatalf("a step and the answer were glued into one message: %q", text)
		}
	}
}

// TestSender_ATurnWithoutCallsStaysOneMessage: the ordinary answer is untouched.
func TestSender_ATurnWithoutCallsStaysOneMessage(t *testing.T) {
	f := newSendServer(t)
	s, cancel := segmentTurn(t, f, Target{UserID: 1})
	defer cancel()

	sayStep(t, s, "Вот ответ целиком.")
	s.Flush()

	waitFor(t, func() bool { return indexOfText(segmentTexts(f), "Вот ответ целиком.") >= 0 }, "the answer")
	if got := len(segmentTexts(f)); got != 1 {
		t.Fatalf("messages sent: %d, want 1", got)
	}
}

// TestSender_AGroupGetsNoSteps: the steps name what the machine does and where,
// which is exactly what a group is not shown. Its answer still arrives.
func TestSender_AGroupGetsNoSteps(t *testing.T) {
	f := newSendServer(t)
	hide := config.GatewayChatConfig{ChatID: stepsGroup, ToolCards: config.ToolCardsHide}
	s, cancel := segmentTurn(t, f, Target{UserID: 1, ChatID: stepsGroup}, hide)
	defer cancel()

	sayStep(t, s, "Проверю, есть ли dot.")
	sayCall(t, s, "call-1", "which dot")
	sayStep(t, s, "Готово: граф во вложении.")
	s.Flush()

	waitFor(t, func() bool { return indexOfText(segmentTexts(f), "Готово: граф во вложении.") >= 0 }, "the group answer")

	texts := segmentTexts(f)
	if indexOfText(texts, "Проверю, есть ли dot.") >= 0 {
		t.Fatalf("a step reached the group: %q", texts)
	}
	if got := len(texts); got != 1 {
		t.Fatalf("messages to the group: %d, want 1 - the answer only (%q)", got, texts)
	}
}

// TestSender_AGroupHearsAnAnswerMadeBeforeTheLastCall: the model sometimes says
// everything before the closing call. A group has seen none of it, so the last
// thing said is what it gets - a turn must not end in silence.
func TestSender_AGroupHearsAnAnswerMadeBeforeTheLastCall(t *testing.T) {
	f := newSendServer(t)
	hide := config.GatewayChatConfig{ChatID: stepsGroup, ToolCards: config.ToolCardsHide}
	s, cancel := segmentTurn(t, f, Target{UserID: 1, ChatID: stepsGroup}, hide)
	defer cancel()

	sayStep(t, s, "Готово, граф во вложении.")
	sayCall(t, s, "call-1", "share_file")
	s.Flush()

	waitFor(t, func() bool { return indexOfText(segmentTexts(f), "Готово, граф во вложении.") >= 0 }, "the last thing the turn said")
}
