//go:build gateway || gateway.max

package max

// The turn's output in one MAX chat.
//
// A turn reads the way a person works through it: first what the agent did -
// tool cards, pictures, documents - and last what it has to say. MAX has no way
// to append to a message and no way to move one down, so the answer is not
// streamed: the sender keeps the text of the whole turn and posts it as the
// last messages of the turn (Flush). A preview posted with the first text would
// stay where it appeared, above every card the turn produced after it.
//
// An answer longer than one message continues in further messages. MAX caps a
// message at 4000 characters (schema.yaml, NewMessageBody.text maxLength) and
// refuses more, so a longer answer is cut into pieces that each fit and none
// of it is dropped; the pieces go out in order as the closing messages.
//
// Buttons are attachments here, not text: a permission request and a question
// with options go out as one inline_keyboard attachment, and a press comes
// back as a message_callback update carrying the payload of the button. A
// press is answered with POST /answers - a button nobody confirms keeps
// spinning for the person who pressed it, whatever the bot decided - and the
// choice is handed to the prompt that waits for it (Bot.HandleCallback).
//
// The rate is the transport's business, not this file's: every write of the
// client is held at two a second by the pacer in client.go.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/EvilFreelancer/coddy-agent/external/gateway/access"
	"github.com/EvilFreelancer/coddy-agent/external/gateway/sessionstore"
	"github.com/EvilFreelancer/coddy-agent/internal/acp"
	"github.com/EvilFreelancer/coddy-agent/internal/config"
	"github.com/EvilFreelancer/coddy-agent/internal/session"
)

const (
	// maxTextRunes is the text budget of one MAX message: the maxLength of
	// NewMessageBody.text. A longer answer is cut into pieces of this size,
	// never truncated.
	maxTextRunes = 4000
	// flushTimeout bounds the delivery of the final answer.
	flushTimeout = 2 * time.Minute
	// settleTimeout bounds one edit that is not the answer: a prompt being
	// concluded, a refusal being written. A slow API may delay those, never
	// the turn.
	settleTimeout = 5 * time.Second
	// maxButtonsPerRow is how many buttons go into one row of a keyboard.
	maxButtonsPerRow = 3
	// actionAsk is the verb every button payload starts with. One registry
	// serves both kinds of prompt - a permission request and a question with
	// options - and the token that follows tells them apart.
	actionAsk = "ask"
)

// Sender implements acp.UpdateSender for one turn in one chat.
type Sender struct {
	b      *Bot
	ctx    context.Context
	c      *Client
	target Target
	// sessionID is the conversation this turn runs in, empty for a sender that
	// is only about to post something. The mirror reads it off the record of
	// turns in flight to tell its own turn from a stranger's (bot.go, ownTurns;
	// mirror.go, MirrorTurn).
	turnSession string

	// refuseApprovals is set for the turn of somebody who is not the bot's
	// admin: every permission request is refused, the agent's own included.
	refuseApprovals bool

	// pictures is the chat's session, whose saved copies of the pictures its
	// agent was shown are sent into the chat (pictures.go); nil sends none.
	pictures pictureSession
	// files is the same session, asked what a document needs before it leaves:
	// the working directory, and whether this turn is confined to it
	// (documents.go). nil sends no document.
	files fileSession

	mu          sync.Mutex
	responseBuf strings.Builder
	// turnBuf is everything the turn has written, the steps and the closing
	// answer alike. The chat now gets the steps in pieces of their own
	// (closeSegment), so the answer buffer no longer holds them - while the
	// mark the watcher reads must still cover the whole block the transcript
	// keeps (Flush, chatwatch.go).
	turnBuf strings.Builder
	// lastNarration keeps the last step a card-less chat was not shown: a turn
	// that said its piece before the closing call, and wrote nothing after it,
	// still owes a group an answer (Flush).
	lastNarration string
	// detailTokens maps a tool call's id to the token its details button
	// carries, so the output that arrives later lands on the stored call.
	detailTokens map[string]string
	// detailMessages maps a tool call's id to the message the call was posted
	// in, so the command arriving with the call's own update renames that
	// message instead of adding a second one for the same call.
	detailMessages map[string]string
	// afterTool is set when a tool call has run since the last text, so the
	// text that follows starts a paragraph of its own in the closing answer
	// instead of running into the sentence before the call.
	afterTool bool
	// hideTools keeps the cards of this turn out of the chat: a group goes
	// without them (config.ToolCardsHidden), because a card carries the
	// command, the paths in it and whatever the output holds, and a group
	// holds people the machine was not handed to.
	hideTools bool
	// failureTold is set once the card-less chat has heard that a call did not
	// run: the line is one per turn, not one per failed call.
	failureTold bool
	// cards is what this turn has put into the chat, keyed by the card's own
	// text: a tool that gets stuck repeating the same call repeats the same
	// card, and one card carrying a count reads better than ten identical ones
	// (02.12.2026, a browser tool in a loop). cardsPosted and cardsHidden hold
	// the turn's budget: past cardCap the rest are only counted.
	cards       map[string]*cardState
	cardsPosted int
	cardsHidden int
	// filesSent and picturesSent remember the artefacts this turn has already
	// delivered. The core reports a finished call more than once - a call
	// arrives as it starts and again with what it returned - and every report
	// used to send the document again: on 13.12.2026 at 09:00 the same
	// 4 595-byte file reached the chat twice, two seconds apart, and the person
	// rightly asked why there were two. A document is something somebody asked
	// for; a second copy looks like a defect, because it is one.
	filesSent    map[string]bool
	picturesSent map[string]bool
	// detached is set when the chat this turn writes into is switched to another
	// conversation (/resume): the turn keeps running in its own session, which
	// the web UI still shows, but it stops writing into the chat - no text, no
	// cards, no pictures. A document the person asked for is the exception: it
	// was promised in this chat and still arrives (documents.go).
	detached atomic.Bool
}

// Detach stops the turn from writing into its chat. The turn itself is not
// cancelled: it belongs to its own session, and the session keeps the answer.
func (s *Sender) Detach() { s.detached.Store(true) }

// isDetached reports whether the chat of this turn now belongs to another
// conversation.
func (s *Sender) isDetached() bool { return s.detached.Load() }

// sessionID names the session of this turn, for the log.
func (s *Sender) sessionID() string {
	if s.files == nil {
		return ""
	}

	return s.files.GetID()
}

var _ acp.UpdateSender = (*Sender)(nil)

// newSender is the sender of one turn in one chat. Step 5 hands it to the
// session manager; nothing calls it from Start.
func (b *Bot) newSender(ctx context.Context, c *Client, target Target) *Sender {
	s := &Sender{b: b, ctx: ctx, c: c, target: target}
	if b.cfg != nil {
		s.hideTools = b.cfg.ToolCardsHidden(chatRef(target))
	}

	return s
}

// chatRef is the id a chat entry is written under: the chat id itself, and for
// a direct chat, where the platform leaves ChatID empty and names only the
// person, the person's own id - which is the number that chat's entry carries.
func chatRef(target Target) int64 {
	if target.ChatID != 0 {
		return target.ChatID
	}

	return target.UserID
}

// SendSessionUpdate handles the agent's streaming events.
func (s *Sender) SendSessionUpdate(sessionID string, update interface{}) error {
	if s.isDetached() {
		// The chat was switched to another conversation while this turn ran
		// (/resume). Everything the turn says belongs to its own session now,
		// where the web UI shows it; only a document still reaches this chat,
		// because it was asked for here (documents.go).
		if u, ok := update.(acp.ToolCallStatusUpdate); ok && u.Status == "completed" {
			s.sendFiles(sessionID, session.ToolFilesFromMeta(u.Meta))
		}

		return nil
	}

	switch u := update.(type) {
	case acp.BackgroundWakeUpdate:
		// A turn nobody typed opens with what woke the agent.
		s.post("🔔 " + session.BackgroundWakeNote(u))
	case acp.GoalTurnUpdate:
		// The supervisor starts another turn of the goal. The note is what the
		// chat hears about it; the text this turn has written goes out with
		// the answer, below the note, when the turn ends.
		s.post("🎯 " + session.GoalTurnNote(u))
	case acp.SessionGoalUpdate:
		// How the goal ended, or where it stands, said once per change.
		if note := session.GoalEndNote(u); note != "" {
			s.post("🎯 " + note)
		}
	case acp.MessageChunkUpdate:
		if u.Content.Type != acp.ContentTypeText || u.SessionUpdate == acp.UpdateTypeUserMessageChunk {
			return nil
		}
		s.mu.Lock()
		if s.afterTool && s.responseBuf.Len() > 0 {
			// The text that follows a tool call opens a paragraph of its own:
			// the whole turn is delivered as one closing answer, and without
			// the break the sentences around the call would run together.
			s.responseBuf.WriteString("\n\n")
			s.turnBuf.WriteString("\n\n")
		}
		s.afterTool = false
		s.responseBuf.WriteString(u.Content.Text)
		s.turnBuf.WriteString(u.Content.Text)
		s.mu.Unlock()
	case acp.ToolCallUpdate:
		// What the model said before the call is a step of its own, not a
		// paragraph of the closing answer: the chat reads it next to the call
		// it explains, the way the browser shows it (12.12.2026).
		s.closeSegment()
		title := u.Title
		if title == "" {
			title = u.Kind
		}
		if title == "" {
			return nil
		}
		// The platform reports one call twice: as it starts, and again with what
		// it was made with. One call is one card - the later report names the
		// card already standing in the chat instead of adding a second one above
		// it (02.12.2026: every command arrived as «⚙️ browser» with the command
		// right below).
		s.mu.Lock()
		knownToken := s.detailTokens[u.ToolCallID]
		knownMid := s.detailMessages[u.ToolCallID]
		s.afterTool = true
		s.mu.Unlock()
		if knownToken != "" {
			if !s.hideTools && knownMid != "" && s.b.details.setTitle(knownToken, title) {
				s.renameDetails(knownToken, knownMid)
			}

			return nil
		}
		token := s.b.details.put(toolDetail{Title: title})
		s.mu.Lock()
		if s.detailTokens == nil {
			s.detailTokens = make(map[string]string)
		}
		s.detailTokens[u.ToolCallID] = token
		s.mu.Unlock()
		if s.hideTools {
			// The chat goes without the cards: the call stays remembered for
			// the journal and for the failure line, and nothing is posted.
			return nil
		}
		// The call gets a message of its own with the button that opens it: the
		// closing answer would take the button with it.
		if mid := s.postDetails(u.ToolCallID, token, title); mid != "" {
			s.mu.Lock()
			if s.detailMessages == nil {
				s.detailMessages = make(map[string]string)
			}
			s.detailMessages[u.ToolCallID] = mid
			s.mu.Unlock()
		}
	case acp.ToolCallStatusUpdate:
		s.mu.Lock()
		token := s.detailTokens[u.ToolCallID]
		mid := s.detailMessages[u.ToolCallID]
		s.mu.Unlock()
		// A restricted turn is where an attempt to leave the workspace ends:
		// name the tool and the reason in the journal, so the refusal is on
		// record and not only in the chat.
		s.refusalOfNonAdmin(token, u.Status, u.Content)
		// A chat without cards would otherwise hear nothing about a call that
		// did not run, and the answer below would read as though the tool had
		// worked. One line per turn, and without the command: the command is
		// what the cards were hidden for.
		if s.hideTools && toolCallFailed(u.Status) {
			s.tellFailure()
		}
		// The update that starts a call carries its arguments: that is what the
		// call is called by, and it is not the call's output.
		if u.Status == "in_progress" {
			if command, ok := callArguments(u.Content); ok && s.b.details.setCommand(token, command) {
				s.renameDetails(token, mid)
			}
		} else if body := toolCallBody(u.Content); body != "" {
			// What the call returned goes into the entry its button opens. The
			// output arrives here and not with the call itself, which is why the
			// message is posted first and filled in later.
			s.b.details.setBody(token, body)
		}
		// A finished call that showed the model pictures puts them in the
		// chat as it happened, not with the answer (pictures.go). The
		// pictures travel in the update's meta, which is why this case
		// carries them and the one above does not.
		if u.Status == "completed" {
			s.sendPictures(sessionID, session.ToolImagesFromMeta(u.Meta))
			// A finished call that produced a document sends it the same way,
			// by the artefact id in the same _meta (documents.go).
			s.sendFiles(sessionID, session.ToolFilesFromMeta(u.Meta))
		}
	}

	return nil
}

// outgoingAnswer is answer text as a chat can show it: the placement markers of
// shared files exist for the web UI, which draws the artifact card where the
// marker stands, and no messenger renders them. The strip runs on the whole text
// at once, never on each accumulated chunk - a strip trims whitespace, and doing
// it per chunk would eat the spaces and newlines between chunks and glue words
// together. The stored message keeps its markers: only the way out is stripped.
func outgoingAnswer(text string) string {
	return session.StripAssistantContent(text, false, false)
}

// post sends a message of its own: a note that does not belong to the answer.
//
// It travels the answer's road: cut at the platform's limit, retried while the
// platform is briefly quiet, parked when the refusal will stand. Until 22.11.2026
// it did none of that - the mirrored answer of a turn started in the browser went
// out as one text of 11 562 units, MAX answered "Field 'text' size (11562) must be
// at most 4000", and two answers of that evening (17:46 and 17:48) left nothing in
// the chat but a warning in the log.
func (s *Sender) post(text string) bool {
	if s.isDetached() {
		return false
	}
	if s.b.sent.repeat(s.target, text) {
		s.b.log.Debug("max: duplicate line dropped", "target", s.target, "runes", len([]rune(text)))

		return false
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(s.ctx), flushTimeout)
	defer cancel()
	sent := true
	for _, chunk := range splitText(text, maxTextRunes) {
		if !s.sendPiece(ctx, chunk, "line") {
			sent = false
		}
	}

	return sent
}

// toolFailureNote is what a chat without cards hears about a call that did not
// run: the fact, and never the command - the command is exactly what the cards
// were hidden for.
const toolFailureNote = "⚠️ Один из инструментов не сработал, отвечаю тем, что есть."

// closeSegment takes what the model said before a tool call and sends it as its
// own line, then starts the next one empty. Until 12.12.2026 the whole turn went
// out as one closing answer, and the steps the browser shows as separate notes
// ("проверю, есть ли dot", "нет прав sudo, попробую иначе") were glued to the
// answer the person was waiting for. The person asked for the browser's way.
//
// A group gets none of them (hideTools, config.ToolCardsHidden): a step names
// what the machine is doing and often the paths and commands it touches, which
// is exactly why the cards are kept out of a group. The text is remembered in
// that case, so a turn whose answer came before its last call still has
// something to say there (Flush).
func (s *Sender) closeSegment() {
	s.mu.Lock()
	raw := strings.TrimSpace(s.responseBuf.String())
	s.responseBuf.Reset()
	hide := s.hideTools
	if raw != "" && hide {
		s.lastNarration = raw
	}
	s.mu.Unlock()

	if raw == "" || hide {
		return
	}
	text := outgoingAnswer(raw)
	if strings.TrimSpace(text) == "" {
		return
	}
	s.b.log.Debug("max: a step of the turn posted apart", "target", s.target, "runes", len([]rune(text)))
	s.post(text)
}

// toolCallFailed reports whether a status says the call did not run to the end.
// Pending and in_progress are still on their way and completed is done; every
// other status - failed, cancelled, a refusal - is a call the turn went on
// without.
func toolCallFailed(status string) bool {
	switch status {
	case "", "pending", "in_progress", "completed":
		return false
	}

	return true
}

// tellFailure says the line once per turn: a turn that loses three calls is
// still one turn with one problem to report.
func (s *Sender) tellFailure() {
	s.mu.Lock()
	if s.failureTold {
		s.mu.Unlock()

		return
	}
	s.failureTold = true
	s.mu.Unlock()

	s.post(toolFailureNote)
}

// Flush posts the answer of the turn as its closing messages, continued in
// further messages when it does not fit in one. Everything the turn did went
// out before this, so the answer is the last thing the chat receives.
func (s *Sender) Flush() {
	s.mu.Lock()
	raw := s.responseBuf.String()
	whole := s.turnBuf.String()
	text := outgoingAnswer(raw)
	missed := s.lastNarration
	s.responseBuf.Reset()
	s.turnBuf.Reset()
	s.lastNarration = ""
	s.afterTool = false
	s.mu.Unlock()

	if strings.TrimSpace(text) == "" && s.hideTools && strings.TrimSpace(missed) != "" {
		// A card-less chat saw none of the steps, and this turn put its answer
		// before the closing call instead of after it: what it said last is the
		// answer a group gets, so the turn does not end in silence.
		text = outgoingAnswer(missed)
	}

	if s.isDetached() {
		// The answer stays in the session: the chat belongs to another
		// conversation now, and writing it here would mix two of them.
		if strings.TrimSpace(text) != "" {
			s.b.log.Info("max: answer kept in its session, the chat moved on",
				"session", s.sessionID(), "runes", len([]rune(text)))
		}

		return
	}

	// The answer is delivered even when the turn's own context ended - a turn
	// cut off by its timeout still owes the chat what it wrote.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(s.ctx), flushTimeout)
	defer cancel()
	// The cards of the turn are closed before the answer: a call that came ten
	// times keeps one card with a count, and the calls the cap swallowed are
	// named once, so the chat ends the turn as it began it - without a wall.
	s.foldCards(ctx)
	if strings.TrimSpace(text) == "" {
		return
	}
	// The watcher (chatwatch.go) reads the same conversation out of the transcript
	// and would post this answer a second time: it compares the whole text a
	// message holds, while delivery marks one piece at a time, so the whole never
	// matched the pieces (22.11.2026, an answer read twice in the chat). Mark both
	// spellings - the answer as the turn wrote it and as the chat got it - so
	// whatever the transcript keeps is recognised here.
	if s.files != nil {
		if t := strings.TrimSpace(whole); t != "" {
			s.b.selfPosted.mark(s.files.GetID(), t)
		}
		s.b.selfPosted.mark(s.files.GetID(), strings.TrimSpace(outgoingAnswer(whole)))
	}
	for _, chunk := range splitText(text, maxTextRunes) {
		s.deliver(ctx, chunk)
	}
}

// deliver posts one piece of the answer. The pieces go out in order, one after
// another, so the closing answer reads the way the turn wrote it.
func (s *Sender) deliver(ctx context.Context, text string) {
	if s.b.sent.repeat(s.target, text) {
		s.b.log.Debug("max: duplicate answer dropped", "target", s.target, "runes", len([]rune(text)))

		return
	}
	s.sendPiece(ctx, text, "answer")
}

// sendPiece is the last road of every message out, an answer and a line of the
// gateway's own alike. One attempt used to be all an answer got: on 19.11.2026 an
// answer written in thirteen seconds died because the platform went quiet for
// fifteen, so the retry and, failing that, the outbox are what turn a blip into a
// delay instead of silence (delivery.go). The label only names the sender in the
// log - "answer not delivered" or "line not delivered".
func (s *Sender) sendPiece(ctx context.Context, text, what string) bool {
	if err := s.b.sendText(ctx, s.c, s.target, text); err != nil {
		s.b.log.Warn("max: "+what+" not delivered", "err", err, "target", s.target)
		s.b.park(s.target, text)

		return false
	}
	// The watcher (chatwatch.go) must not post this text again as though a turn
	// of another window had written it.
	if s.files != nil {
		s.b.selfPosted.mark(s.files.GetID(), text)
	}

	return true
}

// refusalOfNonAdmin says in the journal what a restricted turn was stopped at:
// the tool, the status the core gave the call and the first line of what came
// back. Only a turn of somebody who is not the bot's admin is written - a failed
// call in an ordinary turn is the agent's own business, and a journal nobody can
// read is worse than none.
func (s *Sender) refusalOfNonAdmin(token, status string, items []acp.ToolCallResultItem) {
	if !s.refuseApprovals || status == "" || status == "in_progress" || status == "completed" {
		return
	}
	title := "?"
	if d, ok := s.b.details.get(token); ok && d.Title != "" {
		title = d.Title
	}
	reason := firstLine(toolCallBody(items))
	if reason == "" {
		reason = "the core stopped the call"
	}
	s.b.log.Info("max: refusal to a non-admin", "tool", title, "status", status, "reason", reason)
}

// firstLine is the first line of a text, cut to what a journal line can hold.
func firstLine(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	line, _, _ := strings.Cut(text, "\n")

	return shortenRunes(line, 160)
}

// permissionModeOf is the mode a permission request was asked under: the mode
// of the agent that asks (a subagent narrows its own below the session's), else
// the mode of the session the turn runs in. Both empty means the caller did not
// say, and the request is a question.
func permissionModeOf(params acp.PermissionRequestParams) string {
	if m := strings.TrimSpace(params.EffectivePermissionMode); m != "" {
		return m
	}

	return strings.TrimSpace(params.SessionPermissionMode)
}

// RequestPermission asks the chat about a tool call of a subagent, with one
// button per option, and waits for the press. What the chat's own agent asks is
// allowed without asking: the operator who configured the bot decided that,
// which is what the mode stamped on the request says.
func (s *Sender) RequestPermission(ctx context.Context, params acp.PermissionRequestParams) (*acp.PermissionResult, error) {
	if s.refuseApprovals {
		s.b.log.Info("max: refusal to a non-admin",
			"tool", firstLine(permissionText(params)), "status", "asked",
			"reason", "a non-admin turn approves nothing")

		return &acp.PermissionResult{Outcome: "cancelled", OptionID: "reject"}, nil
	}
	// A request says which mode it was asked under in one of two places: the
	// mode of the agent that asks (a subagent narrows it below its parent's) or
	// the mode of the session the turn runs in. The core's own gate stamps the
	// second and leaves the first empty, so reading the first alone made every
	// request look unstamped and asked the person about work the "no questions"
	// mode had already allowed (14.11.2026: share_file in a bypass
	// conversation, which asks in every mode - see the core's default branch).
	mode := permissionModeOf(params)
	s.b.log.Debug("max: permission request",
		"tool", firstLine(permissionText(params)),
		"mode", mode,
		"effective", strings.TrimSpace(params.EffectivePermissionMode),
		"session", strings.TrimSpace(params.SessionPermissionMode),
		"forced", params.Forced,
		"options", len(params.Options))
	// Only "no questions" lets the chat answer for the person, and never a
	// forced prompt: a hook's ask and a command the safety check did not clear
	// are for a person in every mode. An empty pair of stamps is not "no
	// questions" either: the caller asks us only after deciding by itself that a
	// person has to answer, and answering it silently gave an approval nobody
	// saw while the window kept waiting for a press that never came
	// (13.11.2026).
	if !params.Forced && mode == config.PermModeBypass {
		return &acp.PermissionResult{Outcome: "allow", OptionID: "allow"}, nil
	}
	refuse := &acp.PermissionResult{Outcome: "cancelled", OptionID: "reject"}
	if len(params.Options) == 0 {
		return refuse, nil
	}
	labels := make([]string, len(params.Options))
	for i, opt := range params.Options {
		labels[i] = optionText(opt.Name, opt.OptionID, i)
	}
	chosen, ok := s.askOptions(ctx, permissionText(params), labels)
	if !ok {
		return refuse, nil
	}

	return &acp.PermissionResult{Outcome: "selected", OptionID: params.Options[chosen].OptionID}, nil
}

// RequestQuestion posts the question and, when it offers options, waits for one
// of them to be pressed. A question without options has no form here: it goes
// out as text and the person answers with their next message, which is why such
// a question contributes no answer.
func (s *Sender) RequestQuestion(ctx context.Context, params acp.QuestionRequestParams) (*acp.QuestionResult, error) {
	if len(params.Questions) == 0 {
		return &acp.QuestionResult{}, nil
	}
	answers := make([][]string, 0, len(params.Questions))
	for _, q := range params.Questions {
		text := questionText(q)
		if len(q.Options) == 0 {
			s.post(text)
			answers = append(answers, nil)
			continue
		}
		names := make([]string, len(q.Options))
		for i, opt := range q.Options {
			names[i] = optionText(opt.Label, "", i)
		}
		// The options are listed in the message and the buttons carry their
		// letters: a platform cuts a button's label down to a word, so the text
		// of an option has to live where nothing cuts it.
		got, ok := s.askChoice(ctx, listedQuestion(text, names), optionLetters(len(names)), names, true)
		if !ok {
			answers = append(answers, nil)
			continue
		}
		if got.text != "" {
			answers = append(answers, []string{got.text})
			continue
		}
		answers = append(answers, []string{names[got.index]})
	}

	return &acp.QuestionResult{Answers: answers}, nil
}

// askOptions posts text with one button per option and waits for a press. It
// answers with the place of the pressed option and true, or -1 and false when
// nobody pressed anything before the turn ended. The message is settled either
// way: it says how the prompt ended and loses its keyboard, so no button of a
// finished prompt can be pressed again.
func (s *Sender) askOptions(ctx context.Context, text string, options []string) (int, bool) {
	got, ok := s.askChoice(ctx, text, options, options, false)
	if !ok || got.ask || got.text != "" {
		return -1, false
	}

	return got.index, true
}

// askChoice is askOptions for a prompt whose buttons are shorter than the options
// they stand for: the settled message names the chosen option in full, so the
// note does not say "✅ B". With written set it also offers to take the answer as
// a written message: the browser has a field for that, and the chat must not be
// poorer than the browser.
func (s *Sender) askChoice(ctx context.Context, text string, buttons, spoken []string, written bool) (pressAnswer, bool) {
	// A prompt that is already out of date is not posted at all: the answer
	// arrived before it went out, so there is nothing left to ask.
	if ctx.Err() != nil {
		return pressAnswer{}, false
	}
	token, answers := s.b.asked.offer(s.target, buttons)
	defer s.b.asked.drop(token)
	// The prompt itself goes out on a context of its own: the answer may arrive
	// while the message is still on the wire, and a send cut in the middle may
	// well reach the chat - leaving a keyboard nobody can take away, because the
	// id that would take it never came back.
	sendCtx, sendCancel := context.WithTimeout(context.WithoutCancel(s.ctx), settleTimeout)
	defer sendCancel()
	rows := optionRows(token, buttons)
	if written {
		rows = append(rows, customAnswerRow(token))
	}
	mid, err := s.c.Send(sendCtx, Outgoing{Target: s.target, Text: text, Buttons: rows})
	if err != nil {
		s.b.log.Warn("max: prompt not delivered", "err", err, "target", s.target)

		return pressAnswer{}, false
	}
	for {
		select {
		case got := <-answers:
			switch {
			case got.drop:
				s.settle(mid, text, endedNote(ctx))

				return pressAnswer{}, false
			case got.ask:
				// The person took the card, not an option: the prompt stays and
				// says what is expected, and their next text is the answer.
				s.settle(mid, text, customAnswerNote)
			case got.text != "":
				s.settle(mid, text, "✅ "+shortenRunes(got.text, answerNoteRunes))

				return got, true
			default:
				s.settle(mid, text, "✅ "+spoken[got.index])

				return got, true
			}
		case <-ctx.Done():
			s.settle(mid, text, endedNote(ctx))

			return pressAnswer{}, false
		case <-s.ctx.Done():
			s.settle(mid, text, endedNote(ctx))

			return pressAnswer{}, false
		}
	}
}

// The button that takes the answer as a written message, what the card says while
// it waits for one, and the payload that names the button among the options.
const (
	customAnswerButton = "✍️ Свой ответ"
	customAnswerNote   = "✍️ Свой ответ: напишите его следующим сообщением."
	customAnswerChoice = "custom"
	// answerNoteRunes caps what the settled card repeats of a written answer: the
	// card already shows the question, and MAX refuses a message of over 4000.
	answerNoteRunes = 400
)

// customAnswerRow is the row under the options that turns the prompt into one
// waiting for a written answer.
func customAnswerRow(token string) []Button {
	return []Button{{Text: customAnswerButton, Payload: actionAsk + ":" + token + ":" + customAnswerChoice}}
}

// listedQuestion puts every option under the question, so the whole text of an
// option is readable where the platform cuts a button's own label down to a word.
func listedQuestion(text string, options []string) string {
	letters := optionLetters(len(options))
	lines := make([]string, len(options))
	for i, option := range options {
		lines[i] = letters[i] + " — " + option
	}

	return shortenRunes(text+"\n\n"+strings.Join(lines, "\n"), maxTextRunes)
}

// optionLetters names the options A, B, C ... and numbers them past the alphabet,
// so a prompt of any size still has a button per option.
func optionLetters(n int) []string {
	letters := make([]string, n)
	for i := range letters {
		if i < 26 {
			letters[i] = string(rune('A' + i))
			continue
		}
		letters[i] = strconv.Itoa(i + 1)
	}

	return letters
}

// endedNote says how a prompt nobody pressed ended. A prompt withdrawn because
// the same question was answered on another surface says so: "Больше не жду"
// would read as if the person had let it pass.
func endedNote(ctx context.Context) string {
	if errors.Is(context.Cause(ctx), session.ErrAnsweredElsewhere) {
		return "✅ Ответ дан в другом окне."
	}

	return "Больше не жду."
}

// settle ends a prompt: the message keeps its text, says how it ended and
// loses its keyboard (an empty attachments list is how an edit takes one away).
func (s *Sender) settle(messageID, text, note string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(s.ctx), settleTimeout)
	defer cancel()
	if err := s.c.EditMessage(ctx, messageID, text+"\n\n"+note, [][]Button{}); err != nil {
		s.b.log.Debug("max: prompt message not settled", "err", err, "message_id", messageID)
	}
}

// HandleCallback answers a button press: it confirms the press, so the button
// stops spinning for whoever pressed it, and hands the choice to the prompt
// that waits for it. A model-keyboard press changes the session's model and
// edits the menu in place. A press that belongs to no prompt and no model
// menu - a stale message whose turn has ended, a payload this bot never wrote
// - is confirmed too: a button the bot will not act on must not keep the
// keyboard of the messenger waiting.
//
// Step 5 calls this from the poll loop; nothing calls it from Start.
func (b *Bot) HandleCallback(ctx context.Context, c *Client, u Update) error {
	cb, err := u.Pressed()
	if err != nil {
		return err
	}
	if strings.TrimSpace(cb.CallbackID) == "" {
		return fmt.Errorf("max: %s update carries no callback_id", u.UpdateType)
	}
	// Access is checked again here, not only where the message came in: a
	// keyboard outlives the turn that drew it, and a person whose access was
	// withdrawn in between must not go on pressing yesterday's buttons. The
	// press is still confirmed, so the messenger's keyboard stops spinning -
	// it is only not acted on.
	if in := b.callbackInbound(u, cb); !b.allowed(in.chatID, in.userID, in.isGroup) {
		return c.AnswerCallback(ctx, cb.CallbackID, "")
	}

	action, payload, ok := strings.Cut(cb.Payload, ":")
	if ok && action == callbackActionModel && payload != "" {
		note, err := b.handleModelAction(ctx, c, u, cb)
		if err != nil {
			b.log.Debug("max: model action failed", "err", err)
		}
		return c.AnswerCallback(ctx, cb.CallbackID, note)
	}
	// A resume tap redraws the menu or switches the chat to another session,
	// and the message it edits says what happened: the press is confirmed
	// without a notification over it.
	if ok && action == callbackActionResume && payload != "" {
		if err := b.handleResumeAction(ctx, c, u, payload); err != nil {
			b.log.Debug("max: resume action failed", "err", err)
		}
		return c.AnswerCallback(ctx, cb.CallbackID, "")
	}

	// A details press opens a tool call in the message that carries it, or
	// turns its pages: the message itself says what happened, so the press is
	// confirmed without a notification over it.
	if ok && action == callbackActionDetails && payload != "" {
		if err := b.handleDetailsAction(ctx, c, u, payload); err != nil {
			b.log.Debug("max: details action failed", "err", err)
		}

		return c.AnswerCallback(ctx, cb.CallbackID, "")
	}

	note, _ := b.resolvePress(u, cb)

	return c.AnswerCallback(ctx, cb.CallbackID, note)
}

// handleDetailsAction opens a tool call into the message that carries it, turns
// its pages, or folds it back to one line. The message is edited in place, so
// the chat keeps one message per call instead of one per page it was read on.
func (b *Bot) handleDetailsAction(ctx context.Context, c *Client, u Update, payload string) error {
	token, pagePart, _ := strings.Cut(payload, ":")
	page := 0
	if pagePart != "" {
		n, err := strconv.Atoi(pagePart)
		if err != nil {
			return fmt.Errorf("max: details payload %q carries no page: %w", payload, err)
		}
		page = n
	}
	d, ok := b.details.get(token)
	if !ok {
		return fmt.Errorf("max: details %q are gone", token)
	}
	mid := u.MessageKey()
	if strings.TrimSpace(mid) == "" {
		return fmt.Errorf("max: details press carries no message id")
	}
	text, buttons := detailsView(token, d, page)

	return c.EditMessage(ctx, mid, text, buttons)
}

// handleModelAction resolves and applies a model-button press. It returns the
// notification shown to the presser, or an error if the update is incomplete.
func (b *Bot) handleModelAction(ctx context.Context, c *Client, u Update, cb Callback) (string, error) {
	from := pressedBy(u, cb)
	if from.UserID == 0 {
		return "", fmt.Errorf("max: model callback has no user")
	}

	chatID := u.ChatID
	if chatID == 0 {
		m, err := u.Body()
		if err == nil {
			chatID = m.Recipient.ChatID
		}
	}

	// Load the message body to learn whether the chat is a group. A callback
	// update may carry the original message; if it does not, treat it as a
	// direct chat - the message_id still lets us edit the menu.
	isGroup := false
	if m, err := u.Body(); err == nil && m.Recipient.ChatType != "dialog" {
		isGroup = true
	}

	// The model and the session are the admins' to change in a group - and the
	// model is theirs in a personal chat too: what the session runs on decides
	// what every later turn costs, and the chat of the plain user was the one
	// place where the menu still opened (29.10.2026).
	if !b.cfg.IsAdmin(from.UserID) {
		b.log.Debug("max: callback refused", "reason", "admin-only", "action", callbackActionModel, "user", from.UserID, "chat", chatID)
		return adminOnlyNote, nil
	}

	isolation := access.EffectiveIsolation(chatID, b.cfg)
	key := sessionstore.SessionKey(adapterName, chatID, from.UserID, isolation, isGroup)
	dir, promised, dirErr := b.turnDir(ctx, chatID, isGroup)
	if dirErr != nil {
		b.log.Warn("max: group directory", "err", dirErr, "chat", chatID)
		return "", nil
	}
	st, err := b.ensureSession(ctx, key, dir, promised)
	if err != nil {
		b.log.Warn("max: callback session", "err", err, "user", from.UserID, "chat", chatID)
		return "❌ Session error: " + err.Error(), nil
	}

	b.log.Debug("max: callback",
		"action", callbackActionModel,
		"payload", cb.Payload,
		"session", st.GetID(),
		"user", from.UserID,
		"chat", chatID,
	)

	note, _, err := b.handleModelCallback(ctx, c, u, cb, st)
	return note, err
}

// resolvePress gives a press to the prompt behind its payload and answers with
// the notification the presser sees: the label of the button that was pressed,
// or "" when the press belongs to no prompt that still waits.
func (b *Bot) resolvePress(u Update, cb Callback) (string, bool) {
	from := pressedBy(u, cb).UserID
	action, rest, ok := strings.Cut(cb.Payload, ":")
	if !ok || action != actionAsk {
		b.log.Debug("max: press from no prompt", "payload", cb.Payload, "user", from)

		return "", false
	}
	token, digits, ok := strings.Cut(rest, ":")
	if !ok {
		return "", false
	}
	if digits == customAnswerChoice {
		if !b.asked.arm(token, from) {
			b.log.Debug("max: press refused", "payload", cb.Payload, "user", from)

			return "", false
		}
		b.log.Debug("max: prompt waits for a written answer", "user", from)

		return customAnswerButton, true
	}
	index, err := strconv.Atoi(digits)
	if err != nil {
		return "", false
	}
	label, ok := b.asked.resolve(token, index, from)
	if !ok {
		b.log.Debug("max: press refused", "payload", cb.Payload, "user", from)

		return "", false
	}
	b.log.Debug("max: press answered", "user", from, "choice", label)

	return "✅ " + label, true
}

// pressedBy is the person who pressed a button: MAX puts them in the callback
// itself. The update's own user is the fallback, and the message the keyboard
// sits on is no help at all - the bot wrote it, so a press read from the
// message came back as the bot and every press was refused as somebody else's.
func pressedBy(u Update, cb Callback) User {
	if cb.User.UserID != 0 {
		return cb.User
	}

	return u.From()
}

// presses holds the prompts waiting for a button press, keyed by the token
// their buttons carry. The zero value is ready to use, so a Bot carries one
// without a constructor.
type presses struct {
	mu      sync.Mutex
	pending map[string]*press
}

// pressAnswer is what a prompt got: the place of the pressed option, a request
// for a written answer, the written answer itself, or the end of the wait when
// nobody will answer any more.
type pressAnswer struct {
	index int    // the pressed option, -1 when nobody pressed one
	text  string // what the person wrote, when they wrote it
	ask   bool   // the person asked to write the answer instead of pressing
	drop  bool   // the wait is over: a command took the person away from it
}

// press is one prompt waiting for its answer: who it was asked of, the options
// it offered, whether it now waits for a written answer, and the channel its
// answer arrives on.
type press struct {
	target  Target
	options []string
	written bool
	answer  chan pressAnswer
}

// offer registers a prompt under a fresh token and returns the token and the
// channel the answer arrives on.
func (p *presses) offer(target Target, options []string) (string, chan pressAnswer) {
	token := newPromptToken()
	answers := make(chan pressAnswer, 1)
	p.mu.Lock()
	if p.pending == nil {
		p.pending = make(map[string]*press)
	}
	p.pending[token] = &press{target: target, options: options, answer: answers}
	p.mu.Unlock()

	return token, answers
}

// drop withdraws a prompt nobody waits for any more.
func (p *presses) drop(token string) {
	p.mu.Lock()
	delete(p.pending, token)
	p.mu.Unlock()
}

// resolve hands a press to the prompt behind token and answers with the label
// of the option it chose. It refuses a token nobody waits for, an option the
// prompt never offered, a prompt already answered, and a press from somebody
// other than the person a private prompt was asked of; a press in a shared
// chat is anybody's, since the session there is shared.
func (p *presses) resolve(token string, index int, userID int64) (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	e := p.pending[token]
	if e == nil || index < 0 || index >= len(e.options) {
		return "", false
	}
	if e.target.UserID != 0 && e.target.UserID != userID {
		return "", false
	}
	select {
	case e.answer <- pressAnswer{index: index}:
	default:
		return "", false
	}
	delete(p.pending, token)

	return e.options[index], true
}

// arm turns a prompt into one waiting for a written answer: the person pressed
// the button that says they will write it, and the prompt stays behind to take
// that message.
func (p *presses) arm(token string, userID int64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	e := p.pending[token]
	if e == nil || e.written {
		return false
	}
	if e.target.UserID != 0 && e.target.UserID != userID {
		return false
	}
	select {
	case e.answer <- pressAnswer{ask: true}:
	default:
		return false
	}
	e.written = true

	return true
}

// armed reports whether this person was told to write the answer to a prompt.
func (p *presses) armed(userID int64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, e := range p.pending {
		if e.written && (e.target.UserID == 0 || e.target.UserID == userID) {
			return true
		}
	}

	return false
}

// disarm withdraws the wait for a written answer: a command is never an answer,
// and the prompt a person walked away from must not swallow their next question.
func (p *presses) disarm(userID int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for token, e := range p.pending {
		if e.written && (e.target.UserID == 0 || e.target.UserID == userID) {
			// The question has to end with the wait: nothing else would ever
			// arrive on its channel, and the turn would stand there until it
			// timed out.
			select {
			case e.answer <- pressAnswer{drop: true}:
			default:
			}
			delete(p.pending, token)
		}
	}
}

// write hands the message a person typed to the prompt that waits for it. It
// answers false when no prompt of this person waits for a written answer, and
// the message goes on to be an ordinary one.
func (p *presses) write(userID int64, text string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for token, e := range p.pending {
		if !e.written {
			continue
		}
		if e.target.UserID != 0 && e.target.UserID != userID {
			continue
		}
		select {
		case e.answer <- pressAnswer{text: text}:
		default:
			return false
		}
		delete(p.pending, token)

		return true
	}

	return false
}

// newPromptToken is the unguessable key of one prompt. A press carries it back
// and a token nobody waits for is refused, so it is drawn from the system
// random source rather than counted.
func newPromptToken() string {
	var b [8]byte
	_, _ = rand.Read(b[:])

	return hex.EncodeToString(b[:])
}

// optionRows lays options out as an inline keyboard, one button per option and
// at most maxButtonsPerRow in a row. Every payload names the prompt and the
// place of the option, which is what a press is resolved with.
func optionRows(token string, options []string) [][]Button {
	var rows [][]Button
	var row []Button
	for i, label := range options {
		row = append(row, Button{Text: label, Payload: actionAsk + ":" + token + ":" + strconv.Itoa(i)})
		if len(row) == maxButtonsPerRow {
			rows = append(rows, row)
			row = nil
		}
	}
	if len(row) > 0 {
		rows = append(rows, row)
	}

	return rows
}

// optionText names one option: its own name when it has one, the fallback
// otherwise. A button cannot be empty - MAX would refuse the keyboard - and an
// option nobody named is better pressed by its place than not at all.
func optionText(name, fallback string, index int) string {
	if text := strings.TrimSpace(name); text != "" {
		return text
	}
	if text := strings.TrimSpace(fallback); text != "" {
		return text
	}

	return fmt.Sprintf("Вариант %d", index+1)
}

// permissionText is what the chat is asked about.
func permissionText(params acp.PermissionRequestParams) string {
	title := strings.TrimSpace(params.ToolCall.Title)
	if title == "" {
		title = "Субагент просит разрешение"
	}
	text := "🔐 " + title
	for _, c := range params.ToolCall.Content {
		if body := strings.TrimSpace(c.Content.Text); body != "" {
			if r := []rune(body); len(r) > permissionBodyRunes {
				body = string(r[:permissionBodyRunes]) + "…"
			}
			text += "\n\n" + body
			break
		}
	}

	return text
}

// permissionBodyRunes is how much of a tool call's body the prompt quotes, so
// the message has room for its own text and for the keyboard below it.
const permissionBodyRunes = 3000

// questionText is what a question says: its header, when it has one, above the
// question itself.
func questionText(q acp.QuestionPrompt) string {
	text := strings.TrimSpace(q.Question)
	if header := strings.TrimSpace(q.Header); header != "" {
		text = header + "\n" + text
	}

	return text
}

// previewText is the tail of the answer, as the live message shows it.
func previewText(text string, limit int) string {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	r := []rune(text)

	return "…" + string(r[len(r)-limit:])
}

// splitText cuts text into the pieces one message each: no piece is longer than
// limit in the units MAX itself counts (UTF-16 code units, see textUnits). A rune
// count would not do - 4000 emoji are 8000 units, and the platform refuses the
// whole message with "Field 'text' size (8000) must be at most 4000".
//
// The count is taken on what actually leaves the machine, not on the text as
// written. Client.Send passes the text through quietLinks, which puts a
// zero-width space after every dot of a host-like word so MAX stops drawing
// preview cards and blue links; each of those is one more unit for the platform.
// Measuring the raw text therefore let a piece of 3 967 units arrive as 4 009 and
// be refused - the answer of 22.11.2026 that sat in the outbox and could never go
// out, because the dot count of a technical answer is not a rounding error.
//
// Pieces prefer a paragraph break, then a line break, then a space, and never cut
// a rune in two. They hold the whole text between them: an answer that does not
// fit in one message continues in the next instead of being truncated.
func splitText(text string, limit int) []string {
	if limit <= 0 {
		limit = maxTextRunes
	}
	if sentUnits(text) <= limit {
		return []string{text}
	}
	var pieces []string
	rest := text
	for sentUnits(rest) > limit {
		r := []rune(rest)
		cut := unitsFitForSend(r, limit)
		if br := lastBreak(r[:cut]); br > 0 && br < cut {
			cut = br
		}
		head := strings.TrimRight(string(r[:cut]), " \t\n")
		tail := strings.TrimLeft(string(r[cut:]), "\n")
		if head == "" {
			// A run of text with no break in it at all: cut at the limit.
			head, tail = string(r[:cut]), string(r[cut:])
		}
		pieces = append(pieces, head)
		rest = tail
	}
	if rest != "" {
		pieces = append(pieces, rest)
	}

	return pieces
}

// sentUnits is how many units MAX counts for text it is given: the UTF-16 length
// of the text after quietLinks has done its work, which is exactly what
// Client.Send puts in the body.
func sentUnits(text string) int {
	return textUnits(quietLinks(text))
}

// clipSent cuts text down to budget units of the form that is actually sent,
// ending with an ellipsis when anything had to go. It is what a caption or a
// card body asks for: a rune count there let the platform refuse the message
// (cross-review 06.12.2026).
func clipSent(text string, budget int) string {
	if budget <= 1 {
		return "…"
	}
	if sentUnits(text) <= budget {
		return text
	}
	r := []rune(text)
	cut := unitsFitForSend(r, budget-1)

	return strings.TrimRight(string(r[:cut]), " \t\n") + "…"
}

// unitsFitForSend is the length of the longest prefix of r whose sent form the
// platform counts as no more than budget units. The first guess is the raw fit;
// every defused dot then costs one more unit, so the cut moves back by the
// overrun and the guess is repeated until it holds. At least one rune is always
// taken, so a caller walking the text cannot stand still.
func unitsFitForSend(r []rune, budget int) int {
	cut := unitsFit(r, budget)
	for cut > 1 {
		over := sentUnits(string(r[:cut])) - budget
		if over <= 0 {
			return cut
		}
		if over >= cut-1 {
			return 1
		}
		cut -= over
	}

	return 1
}

// unitsFit is the length of the longest prefix of r that the platform counts as
// no more than budget units. At least one rune is always taken, so a caller
// walking the text cannot stand still.
func unitsFit(r []rune, budget int) int {
	units := 0
	for i, ch := range r {
		w := 1
		if ch > 0xFFFF {
			w = 2 // a rune outside the basic plane is a surrogate pair
		}
		if units+w > budget {
			if i == 0 {
				return 1
			}

			return i
		}
		units += w
	}

	return len(r)
}

// lastBreak is where a piece ends: the last paragraph break, line break or
// space in the run up to the limit - never before its middle, so a piece is
// not cut shorter than it has to be - or the limit itself when the text has no
// break in it.
func lastBreak(r []rune) int {
	s := string(r)
	for _, sep := range []string{"\n\n", "\n", " "} {
		if i := strings.LastIndex(s, sep); i > len(s)/2 {
			return utf8.RuneCountInString(s[:i])
		}
	}

	return len(r)
}
