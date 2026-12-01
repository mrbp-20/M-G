//go:build gateway || gateway.max

package max

import (
	"fmt"
	"strings"
)

// replyQuoteRunes bounds the quotation that goes into the turn. A person may
// answer a message that is a whole page long, and the agent needs enough of it
// to know what is being answered - not the page again, which is paid for on
// every request of the turn.
const replyQuoteRunes = 400

// replyNote tells the agent which message the person is answering.
//
// Until 01.12.2026 it was never told. MAX sends the quoted message inside the
// reply itself - identifier, sequence and text - and the adapter's message
// structure named none of it, so the quotation was dropped on the way in: an
// answer to a message written a week earlier arrived as a sentence out of
// nowhere, and the agent guessed at the question instead of reading it. The
// person, meanwhile, saw the quotation in their own client and had every reason
// to think the bot could see it too.
//
// Like the identity note, this rides in the surface system prompt rather than in
// the message text: what the person wrote stays exactly as written, and the
// quotation is a fact about the message, not words put into their mouth.
func (b *Bot) replyNote(in inbound) string {
	quote := strings.TrimSpace(in.replyTo)
	if quote == "" {
		return ""
	}

	return fmt.Sprintf("\n\nЧеловек отвечает на сообщение, вот оно дословно:\n«%s»\n"+
		"Отвечай на то, что в нём сказано, а не на догадку о нём.",
		clipRunes(quote, replyQuoteRunes))
}
