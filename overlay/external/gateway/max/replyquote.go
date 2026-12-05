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
// Text was the whole story until 05.12.2026, when the same gap turned up one
// shape further: a reply to a photograph carries no text at all, only the
// picture inside the quotation. The agent was told nothing, the answer said
// nothing about the picture, and the person had to point it out. Now the note
// names the answered attachment, and the file itself rides into the turn
// (dispatch.go) - so "this one" means the picture they quoted.
//
// Like the identity note, this rides in the surface system prompt rather than in
// the message text: what the person wrote stays exactly as written, and the
// quotation is a fact about the message, not words put into their mouth.
func (b *Bot) replyNote(in inbound) string {
	quote := strings.TrimSpace(in.replyTo)
	if quote == "" && len(in.replyFiles) == 0 {
		return ""
	}
	if quote == "" {
		return "\n\n" + b.quotedFilesNote(in)
	}

	note := fmt.Sprintf("\n\nЧеловек отвечает на сообщение, вот оно дословно:\n«%s»\n"+
		"Отвечай на то, что в нём сказано, а не на догадку о нём.",
		clipRunes(quote, replyQuoteRunes))
	if names := quotedFileNames(in.replyFiles); names != "" {
		note += fmt.Sprintf("\nК тому сообщению были приложены: %s.", names)
	}

	return note
}

// quotedFilesNote speaks about an answered message that had no text at all.
// It says whether the file is in hand, because a promise the agent cannot keep
// is worse than a plain "only the words reached me".
func (b *Bot) quotedFilesNote(in inbound) string {
	names := quotedFileNames(in.replyFiles)
	if strings.TrimSpace(names) == "" {
		return ""
	}
	if in.replyAttached > 0 {
		return fmt.Sprintf("Человек отвечает на сообщение без текста: в нём %s. "+
			"Это и есть то, на что он отвечает, — файл приложен к этому ходу ниже, "+
			"он не новое вложение и не его вопрос.", names)
	}

	return fmt.Sprintf("Человек отвечает на сообщение без текста: в нём %s, "+
		"но забрать его не удалось. Суди по словам; если без него непонятно о чём речь — спроси.", names)
}

// quotedFileNames names the attachments of the answered message the way a
// person reads them: "снимок «photo_54744768630.webp»".
func quotedFileNames(files []InboundFile) string {
	named := make([]string, 0, len(files))
	for _, f := range files {
		name := strings.TrimSpace(f.Name)
		label := inboxKindLabel(f.Kind)
		if name == "" {
			named = append(named, label)
			continue
		}
		named = append(named, label+" «"+name+"»")
	}

	return strings.Join(named, ", ")
}

// quotedBlock lists the files of the answered message apart from the person's
// own attachments. Two sets of files in one turn are told apart by their
// heading: without it the agent takes the quoted picture for a new one, and a
// question about "this" reads as a question about nothing.
func quotedBlock(saved []savedFile) string {
	if len(saved) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("\n\nФайлы из сообщения, на которое человек отвечает (цитата, а не новое вложение):")
	for _, f := range saved {
		sb.WriteString("\n- " + inboxKindLabel(f.Kind) + " «" + f.Name + "», " + humanBytes(f.Size))
		if f.Duration > 0 {
			sb.WriteString(", " + durationText(f.Duration))
		}
		sb.WriteString(" — " + f.Path)
	}

	return sb.String()
}
