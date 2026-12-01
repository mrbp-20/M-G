//go:build gateway || gateway.max

package max

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestMessage_ParsesTheReplyLink: the platform sends the quoted message inside
// the reply itself, with its text under message.text. Until 01.12.2026 the
// adapter named no link at all, so the quotation was dropped on the way in.
// The JSON below is the shape MAX actually sent for a reply in a direct chat.
func TestMessage_ParsesTheReplyLink(t *testing.T) {
	raw := `{
		"sender": {"user_id": 19527334, "name": "Владимир Головнин"},
		"recipient": {"chat_id": 485448400, "chat_type": "dialog"},
		"timestamp": 1796114957844,
		"body": {"mid": "mid.000000001cef5ad001a230cb0000000", "seq": 117710179010617879, "text": "Ответ"},
		"link": {
			"type": "reply",
			"message": {
				"mid": "mid.000000001cef5ad001a230c8be602217",
				"seq": 117710179010617878,
				"text": "Две вещи: сначала настройка, потом — про вторую половину сообщения."
			}
		}
	}`

	var m Message
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatalf("the platform's reply no longer parses: %v", err)
	}

	got := m.ReplyTo()
	if !strings.Contains(got.Text, "сначала настройка") {
		t.Errorf("the quoted text was not read: %+v", got)
	}
	if got.Mid != "mid.000000001cef5ad001a230c8be602217" {
		t.Errorf("the quoted message id was not read: %q", got.Mid)
	}
}

// TestMessage_IgnoresALinkThatIsNotAReply: a forwarded or otherwise linked
// message is not an answer to a question, and must not be quoted as one.
func TestMessage_IgnoresALinkThatIsNotAReply(t *testing.T) {
	for _, kind := range []string{"forward", "", "REPLY_LATER"} {
		m := Message{Link: &MessageLink{Type: kind, Message: QuotedMessage{Text: "чужой текст"}}}
		if got := m.ReplyTo(); got.Text != "" {
			t.Errorf("link type %q was taken for a reply: %+v", kind, got)
		}
	}

	var none Message
	if got := none.ReplyTo(); got.Text != "" {
		t.Errorf("a message without a link answers nothing, got %+v", got)
	}
}

// TestReplyNote_QuotesWhatThePersonAnswered: the agent reads the question the
// person answered instead of guessing at it.
func TestReplyNote_QuotesWhatThePersonAnswered(t *testing.T) {
	b := &Bot{cfg: testCfg()}

	note := b.replyNote(inbound{chatID: 485448400, userID: 19527334,
		replyTo: "Сколько файлов в слое и сколько строк в манифесте?"})

	for _, want := range []string{"Человек отвечает на сообщение", "Сколько файлов в слое",
		"а не на догадку о нём"} {
		if !strings.Contains(note, want) {
			t.Errorf("the note does not say %q:\n%s", want, note)
		}
	}
	if !strings.Contains(note, "«") || !strings.Contains(note, "»") {
		t.Errorf("the quotation is not marked as a quotation:\n%s", note)
	}
}

// TestReplyNote_SaysNothingWithoutAReply: an ordinary message must add nothing
// to the turn - no empty heading, no "the person answered nothing".
func TestReplyNote_SaysNothingWithoutAReply(t *testing.T) {
	b := &Bot{cfg: testCfg()}

	for _, in := range []inbound{{chatID: 1, userID: 1}, {chatID: 1, userID: 1, replyTo: "   \n\t "}} {
		if note := b.replyNote(in); note != "" {
			t.Errorf("a message that answers nothing still got a note: %q", note)
		}
	}
}

// TestReplyNote_CutsALongQuote: a reply to a page-long message must not copy the
// page into every request of the turn, and the cut must be visible as a cut.
func TestReplyNote_CutsALongQuote(t *testing.T) {
	b := &Bot{cfg: testCfg()}
	long := strings.Repeat("слово ", 400)

	note := b.replyNote(inbound{chatID: 1, userID: 1, replyTo: long})

	if n := len([]rune(note)); n > replyQuoteRunes+200 {
		t.Errorf("the note is %d runes for a quote bounded by %d", n, replyQuoteRunes)
	}
	if !strings.Contains(note, "…") {
		t.Errorf("the cut is not marked:\n%s", note)
	}
	if strings.Contains(note, strings.Repeat("слово ", 100)) {
		t.Error("the whole long quote was copied into the turn")
	}
}
