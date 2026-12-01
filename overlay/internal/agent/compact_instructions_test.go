package agent

import (
	"strings"
	"testing"

	"github.com/EvilFreelancer/coddy-agent/internal/llm"
)

// A deployment that needs its summaries to keep quotes with attribution, or
// numbers with their units, says so in the config; the stock instructions stay.
func TestCompactionSystemTextAddsTheDeployedInstructions(t *testing.T) {
	const stock = "You are compacting the conversation history"
	got := compactionSystemText("Цитаты — дословно, с автором и датой.")
	if !strings.Contains(got, stock) {
		t.Fatalf("the built-in instructions were lost:\n%s", got)
	}
	if !strings.Contains(got, "Цитаты — дословно") {
		t.Fatalf("the deployed instructions did not make it:\n%s", got)
	}
	if strings.Index(got, stock) > strings.Index(got, "Цитаты — дословно") {
		t.Fatal("the deployed wording came before the built-in format")
	}
}

// An unset key must leave the prompt byte for byte as it was: the setting
// exists to add to the stock behaviour, not to change it by being empty.
func TestCompactionSystemTextWithoutInstructionsIsTheStockPrompt(t *testing.T) {
	for _, extra := range []string{"", "   ", "\n\t ", "  \n\n "} {
		if got := compactionSystemText(extra); got != compactionSystemPrompt {
			t.Fatalf("extra %q changed the stock prompt:\n%s", extra, got)
		}
	}
}

// Deployment requirements are the summarizer's system words, not the user's:
// the transcript message has to stay a transcript.
func TestCompactionRequestPutsDeployedInstructionsInTheSystemPrompt(t *testing.T) {
	const ours = "Числа — с единицами и датами."
	msgs := compactionRequest("", "", "user:\nhi\n", "", ours)
	if len(msgs) != 2 || msgs[0].Role != llm.RoleSystem || msgs[1].Role != llm.RoleUser {
		t.Fatalf("unexpected request shape: %+v", msgs)
	}
	if !strings.Contains(msgs[0].Content, ours) {
		t.Fatalf("the system prompt lacks the deployed words:\n%s", msgs[0].Content)
	}
	if strings.Contains(msgs[1].Content, "Числа — с единицами") {
		t.Fatalf("the deployment wording leaked into the transcript message:\n%s", msgs[1].Content)
	}
	if !strings.Contains(msgs[1].Content, "user:\nhi") {
		t.Fatalf("the transcript is not in the user message:\n%s", msgs[1].Content)
	}
}
