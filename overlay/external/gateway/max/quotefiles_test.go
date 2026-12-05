//go:build gateway || gateway.max

package max

import (
	"encoding/json"
	"strings"
	"testing"
)

// The JSON below is the reply MAX sent on 05.12.2026 at 14:48: the person
// answered a photograph. Its text is empty and the picture sits in
// link.message.attachments - the field the adapter did not name, so the agent
// was told nothing about what was being answered.
const answeredPictureReply = `{
	"sender": {"user_id": 19527334, "name": "Владимир Головнин"},
	"recipient": {"chat_id": 485448400, "chat_type": "dialog"},
	"timestamp": 1796471303447,
	"body": {
		"mid": "mid.000000001cef5ad001a24608aeb16e76",
		"seq": 117733533762722362,
		"text": "А теперь я тебе на эту картинку \"отвечаю\". Смотри принтскины."
	},
	"link": {
		"type": "reply",
		"message": {
			"mid": "mid.000000001cef5ad001a2460672141a39",
			"seq": 117733533762722361,
			"text": "",
			"attachments": [
				{
					"type": "image",
					"payload": {
						"photo_id": 54744768630,
						"token": "AVKVZrmd3Gd358stnhl3f3fYcoyGxRTXNsNpIKm8XLdQWquPF8osKOFmtTgp0T5IuzLVb3OkOoQSIps8ZJJaGASO-lGEXcXeuangKJBWLbe-dgE",
						"url": "https://i.oneme.ru/i?r=B0xHQN0Qr3SEKX3_pN2RNT2_w3elip1uvbKW5TFQykzPWjmywFnsncibEUqfSdPL0vFjUKiLmraDGFA6su3xqE0L4Om2uOa4j3je2rM"
					}
				}
			]
		}
	}
}`

// TestQuotedMessage_KeepsThePictureOfTheAnsweredMessage: an answer to a picture
// carries the picture itself inside the quotation, and the adapter must read it.
// Until 05.12.2026 it read only the text, which is empty here, so the agent saw
// a sentence with no question behind it.
func TestQuotedMessage_KeepsThePictureOfTheAnsweredMessage(t *testing.T) {
	var m Message
	if err := json.Unmarshal([]byte(answeredPictureReply), &m); err != nil {
		t.Fatalf("the platform's reply no longer parses: %v", err)
	}

	quote := m.ReplyTo()
	if strings.TrimSpace(quote.Text) != "" {
		t.Errorf("the quotation had text after all: %q", quote.Text)
	}
	if !quote.Carries() {
		t.Fatal("the picture inside the answered message was dropped")
	}

	files, err := quote.InboundFiles()
	if err != nil {
		t.Fatalf("the answered attachments do not parse: %v", err)
	}
	if len(files) != 1 || files[0].Kind != "image" {
		t.Fatalf("the answered message should carry one picture, got %+v", files)
	}
	if files[0].Name != "photo_54744768630" {
		t.Errorf("the picture is not named after its id: %q", files[0].Name)
	}
	if !strings.HasPrefix(files[0].URL, "https://i.oneme.ru/i?r=") {
		t.Errorf("the address of the picture was not read: %q", files[0].URL)
	}

	pictures, err := quote.ImageAttachments()
	if err != nil || len(pictures) != 1 {
		t.Fatalf("the answered picture is not listed as an image: %+v, %v", pictures, err)
	}
	if pictures[0].PhotoID != 54744768630 {
		t.Errorf("the photo id was not read: %d", pictures[0].PhotoID)
	}
}

// TestReplyNote_NamesThePictureThatIsInHand: when the answered picture reached
// the turn, the note says so and calls it what it is - not "the question".
func TestReplyNote_NamesThePictureThatIsInHand(t *testing.T) {
	b := &Bot{cfg: testCfg()}

	note := b.replyNote(inbound{chatID: 485448400, userID: 19527334,
		replyFiles:    []InboundFile{{Kind: "image", Name: "photo_54744768630.webp", URL: "https://i.oneme.ru/i?r=x"}},
		replyAttached: 1})

	for _, want := range []string{"отвечает на сообщение без текста", "снимок «photo_54744768630.webp»",
		"приложен к этому ходу"} {
		if !strings.Contains(note, want) {
			t.Errorf("the note does not say %q:\n%s", want, note)
		}
	}
	if strings.Contains(note, "дословно") {
		t.Errorf("an empty quotation is quoted as text:\n%s", note)
	}
}

// TestReplyNote_SaysTheTruthWhenThePictureIsNotInHand: a promise the agent
// cannot keep is worse than a plain admission, so a picture that was named but
// not fetched is admitted, not promised.
func TestReplyNote_SaysTheTruthWhenThePictureIsNotInHand(t *testing.T) {
	b := &Bot{cfg: testCfg()}

	note := b.replyNote(inbound{chatID: 485448400, userID: 19527334,
		replyFiles:    []InboundFile{{Kind: "image", Name: "photo_54744768630.webp"}},
		replyAttached: 0})

	if !strings.Contains(note, "забрать его не удалось") {
		t.Errorf("a missing picture is not admitted:\n%s", note)
	}
	if strings.Contains(note, "приложен к этому ходу") {
		t.Errorf("the note promises a picture it does not have:\n%s", note)
	}
}

// TestReplyNote_MentionsFilesBesideTheText: an answered message may carry both a
// text and an attachment, and the agent should hear about both.
func TestReplyNote_MentionsFilesBesideTheText(t *testing.T) {
	b := &Bot{cfg: testCfg()}

	note := b.replyNote(inbound{chatID: 485448400, userID: 19527334,
		replyTo:       "Вот смета, посмотри",
		replyFiles:    []InboundFile{{Kind: "file", Name: "smeta.pdf"}},
		replyAttached: 1})

	for _, want := range []string{"дословно", "Вот смета", "К тому сообщению были приложены",
		"документ «smeta.pdf»"} {
		if !strings.Contains(note, want) {
			t.Errorf("the note does not say %q:\n%s", want, note)
		}
	}
}

// TestQuotedBlock_MarksTheAnsweredFilesApart: two sets of files in one turn are
// told apart by their heading, otherwise the quoted picture reads as a new one.
func TestQuotedBlock_MarksTheAnsweredFilesApart(t *testing.T) {
	block := quotedBlock([]savedFile{
		{Kind: "image", Name: "photo_54744768630.webp", Path: "/srv/work/Max-in/Media/photo_54744768630.webp", Size: 93684},
	})

	for _, want := range []string{"на которое человек отвечает", "цитата, а не новое вложение",
		"снимок «photo_54744768630.webp»", "/srv/work/Max-in/Media/photo_54744768630.webp"} {
		if !strings.Contains(block, want) {
			t.Errorf("the quoted block does not say %q:\n%s", want, block)
		}
	}
	if got := quotedBlock(nil); got != "" {
		t.Errorf("no quoted files should add no block, got %q", got)
	}
}
