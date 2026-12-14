//go:build gateway || gateway.max

package max

// The gateway is transparent both ways: what is written in a chat runs in the
// session the chat is bound to, and a turn somebody starts on another surface -
// the browser, the console - has to read in that chat too. The bot therefore
// offers itself to the process (Runtime.AddChatMirror) as a mirror of the chats
// it owns: a turn nobody's chat started is published into the chat its session
// is bound to, and the person's own line is shown there as well.

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/EvilFreelancer/coddy-agent/external/gateway/sessionstore"
	"github.com/EvilFreelancer/coddy-agent/internal/acp"
	"github.com/EvilFreelancer/coddy-agent/internal/config"
	"github.com/EvilFreelancer/coddy-agent/internal/session"
)

// jobHeaderRunes keeps the header one readable line above the report it marks.
const jobHeaderRunes = 80

// silentJobReport is the whole answer a scheduled job gives when it has nothing
// to report: the run happened, its text stays in the job's own session, and the
// conversation keeps quiet. Compared whole and never as a prefix - a report that
// says "без изменений, но MOEX не ответил" carries news and must be shown.
const silentJobReport = "без изменений"

// isSilentJobReport tells a job's quiet answer from a report with content.
func isSilentJobReport(text string) bool {
	return text == silentJobReport
}

// jobHeader marks a message a scheduled job sends into the conversation: the
// person must see at once that this is not a reply in the dialogue, but a task
// that fired on its own, and which one it was.
func jobHeader(description string, at time.Time) string {
	text := strings.TrimSpace(description)
	if text == "" {
		text = "задание"
	}

	return "⏰ Задание: " + shortenRunes(text, jobHeaderRunes) + " · " + at.Format("02.01, 15:04")
}

// reportSession is the conversation a scheduled job reports into: the chat of an
// administrator of this gateway, read from the binding that chat already holds.
// Nothing is minted here - a gateway whose administrator has never written has
// nowhere to report, and the report then stays in the job's own session.
func (b *Bot) reportSession() (string, bool) {
	if b.store == nil || b.cfg == nil {
		return "", false
	}
	for _, admin := range b.cfg.Admins {
		if admin == 0 {
			continue
		}
		if id := strings.TrimSpace(b.store.Peek(reportKey(admin))); id != "" {
			return id, true
		}
	}

	return "", false
}

// reportKey is the binding key of an administrator's private chat: the same one
// a message typed there is filed under, so a report follows the conversation
// rather than a number kept beside the job.
func reportKey(admin int64) string {
	return sessionstore.SessionKey(adapterName, 0, admin, config.IsolationIndividual, false)
}

// SayJobReport shows a scheduled job's report in the conversation of an
// administrator, headed as the job's own message rather than as a line of the
// dialogue it lands in. It refuses to invent a conversation: a gateway whose
// administrator has never written reports that it has nowhere to report, and
// the caller keeps the text in the job's own session instead of dropping it.
func (b *Bot) SayJobReport(description string, at time.Time, text string) bool {
	text = strings.TrimSpace(text)
	if text == "" {
		return false
	}
	if isSilentJobReport(text) {
		// A quiet answer is not a report: the run's own session keeps it, and the
		// conversation stays free of routine "nothing happened" lines, so that a
		// real failure is not read past among them (22.11.2026).
		if b.log != nil {
			b.log.Debug("max: job report kept quiet", "text", text)
		}

		return false
	}
	sessionID, ok := b.reportSession()
	if !ok {
		return false
	}
	chat, release := b.chatSender(sessionID)
	if chat == nil {
		return false
	}
	defer release()
	chat.post(jobHeader(description, at) + "\n\n" + text)

	return true
}

// MirrorTurn publishes a turn this bot did not start into the chat its session
// is bound to, and hands the turn back untouched when the chat owns it already:
// a message typed in MAX is answered there by the turn itself.
func (b *Bot) MirrorTurn(sessionID string, primary acp.UpdateSender) (acp.UpdateSender, func()) {
	if _, own := primary.(*Sender); own {
		return primary, func() {}
	}
	// A turn this bot started is ours even when the core has wrapped its sender
	// for the other surfaces (session.Mirror, dispatch.go): the wrapper is not a
	// *Sender, and on 13.12.2026 at 09:56 that made the chat a second road for
	// its own turn - the card was dropped by the text guard, the answer by the
	// same, while the permission was asked twice and one 10 902-byte file left
	// as two attachments, 1.5 s apart. The fact is the record of turns in
	// flight, not the type of the sender.
	if b.ownTurn(sessionID) {
		return primary, func() {}
	}
	chat, release := b.chatSender(sessionID)
	if chat == nil {
		return primary, func() {}
	}
	// "typing…" for a turn this bot did not start: a person who writes in the
	// browser must see the same hint as one who writes in MAX, otherwise the chat
	// is silent from the question to the answer (20.11.2026).
	stopTyping := b.mirroredTyping(sessionID)
	stop := func() {
		stopTyping()
		// A turn this bot wraps delivers its own answer (sender.go Flush), while the
		// transcript keeps the same turn as its own messages - one, or several when
		// the model wrote a line before the final answer. Byte comparison between
		// what was delivered and what the transcript holds can never be trusted:
		// on 22.11.2026 the mirror delivered one block of 1 329 units and the
		// watcher (chatwatch.go) posted the same text as 35 + 1 292 under it, so the
		// person read the answer twice. Telling the watcher to start after this
		// block is the fact, not a guess: everything of this turn has been sent.
		//
		// The mark goes FIRST, before release() clears the running state. The
		// watcher skips a conversation while its turn runs, so releasing first left
		// a window in which the turn looked finished while its mark was not yet
		// set - and a tick landing there posted the answer a second time on
		// 22.11.2026 (Merlen's chat, 0.5 s apart). Marking first closes that window
		// by construction; the grace in chatwatch.go covers the rest.
		//
		// A chat that moved away mid-turn delivered nothing - the answer stayed in
		// its session (Flush, detached) - so it gets no such mark and the answer
		// still reaches the chat that holds the conversation now.
		if !chat.isDetached() {
			b.markTurnEnd(sessionID)
		}
		release()
	}
	if primary == nil {
		return chat, stop
	}

	return &mirroredTurn{primary: primary, chat: chat}, stop
}

// rememberChatID records the MAX chat id a store key is written in, learned from
// an inbound message.
func (b *Bot) rememberChatID(key string, chatID int64) {
	if key == "" || chatID == 0 {
		return
	}
	b.chatIDsMu.Lock()
	defer b.chatIDsMu.Unlock()
	if b.chatIDs == nil {
		b.chatIDs = make(map[string]int64)
	}
	b.chatIDs[key] = chatID
}

// chatIDOf answers the chat id last seen for a store key, zero when this bot has
// not seen that chat write since it started.
func (b *Bot) chatIDOf(key string) int64 {
	b.chatIDsMu.Lock()
	defer b.chatIDsMu.Unlock()

	return b.chatIDs[key]
}

// mirroredTyping shows the "typing…" hint in the chat while a turn started
// elsewhere runs, and stops it when the turn is over.
//
// The hint travels to a chat id, and a private conversation's key carries the
// person instead: the id comes from the last message that chat sent, which is why
// a conversation nobody has written in since the start shows no hint rather than
// guessing one.
func (b *Bot) mirroredTyping(sessionID string) func() {
	key, ok := b.store.KeyFor(sessionID)
	if !ok {
		return func() {}
	}
	chatID := b.chatIDOf(key)
	if chatID == 0 {
		return func() {}
	}

	return b.typingKeepAlive(b.watchContext(), chatID)
}

// Say shows in the bound chat a line written on another surface, so a
// conversation opened in the browser reads in MAX as it does there.
func (b *Bot) Say(sessionID, text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	chat, release := b.chatSender(sessionID)
	if chat == nil {
		return
	}
	defer release()
	chat.post("🌐 " + text)
	// The watcher (chatwatch.go) reads the same conversation and would otherwise
	// send this line a second time, without the mark: on 20.11.2026 every turn
	// started in the browser reached the chat twice, once from here and once
	// from there. Remembering what this road delivered keeps the two apart, and
	// leaves the watcher its own job - an answer the mirror never saw, a turn the
	// runtime starts by itself.
	b.selfPosted.mark(sessionID, text)
}

// chatSender builds the sender of the chat the session is bound to, with nil
// when this bot serves no such chat or is not connected right now.
func (b *Bot) chatSender(sessionID string) (*Sender, func()) {
	target, ok := b.boundChat(sessionID)
	if !ok {
		return nil, func() {}
	}
	c := b.connectedClient()
	if c == nil {
		return nil, func() {}
	}
	ctx := b.turnContext(context.Background())
	chat := b.newSender(ctx, c, target)
	// The chat's own session, so the pictures its agent reads are shown there
	// (pictures.go) - the same as the turn of a message typed in MAX.
	dir, _, dirErr := b.turnDir(ctx, target.ChatID, target.ChatID < 0)
	if dirErr != nil {
		b.log.Warn("max: mirror directory", "err", dirErr, "chat", target.ChatID)
		return chat, chat.Flush
	}
	if st, err := b.runner.EnsureHTTPSession(ctx, sessionID, dir); err == nil {
		// The same session answers both questions. Without files a document the
		// agent made in a browser, console or background turn has no road to the
		// chat at all: sendFiles sees no session, warns, and the person reads an
		// answer whose file never came (cross-review 06.12.2026).
		chat.files = st
		chat.pictures = st
	}

	return chat, chat.Flush
}

// boundChat is the chat a session is bound to, read from the map of the chats
// this bot serves: a direct chat is keyed by its person, a group by its chat.
func (b *Bot) boundChat(sessionID string) (Target, bool) {
	key, ok := b.store.KeyFor(sessionID)
	if !ok || !strings.HasPrefix(key, adapterName+":") {
		return Target{}, false
	}
	rest := strings.TrimPrefix(key, adapterName+":")
	if v, ok := strings.CutPrefix(rest, "user:"); ok {
		id, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		if err != nil || id == 0 {
			return Target{}, false
		}

		return Target{UserID: id}, true
	}
	if v, ok := strings.CutPrefix(rest, "chat:"); ok {
		idPart, _, _ := strings.Cut(v, ":")
		id, err := strconv.ParseInt(strings.TrimSpace(idPart), 10, 64)
		if err != nil || id == 0 {
			return Target{}, false
		}

		return Target{ChatID: id}, true
	}

	return Target{}, false
}

// mirroredTurn fans a turn out to the chat that belongs to it and to the
// surface that started it. A question or a permission prompt is asked on both:
// the person may be reading the page or the chat, and a turn that waits for an
// answer nobody can give stalls where it stands.
type mirroredTurn struct {
	primary acp.UpdateSender
	chat    *Sender
}

func (m *mirroredTurn) SendSessionUpdate(sessionID string, update interface{}) error {
	if m.chat != nil {
		_ = m.chat.SendSessionUpdate(sessionID, update)
	}
	if m.primary == nil {
		return nil
	}

	return m.primary.SendSessionUpdate(sessionID, update)
}

func (m *mirroredTurn) RequestPermission(ctx context.Context, params acp.PermissionRequestParams) (*acp.PermissionResult, error) {
	refuse := &acp.PermissionResult{Outcome: "cancelled", OptionID: "reject"}
	asks := make([]func(context.Context) (*acp.PermissionResult, error), 0, 2)
	if m.primary != nil {
		asks = append(asks, func(ctx context.Context) (*acp.PermissionResult, error) {
			return m.primary.RequestPermission(ctx, params)
		})
	}
	if m.chat != nil {
		asks = append(asks, func(ctx context.Context) (*acp.PermissionResult, error) {
			return m.chat.RequestPermission(ctx, params)
		})
	}
	res, err := firstAnswer(ctx, session.PressedPermission, asks...)
	if res != nil {
		return res, nil
	}
	if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
		return refuse, err
	}

	return refuse, nil
}

func (m *mirroredTurn) RequestQuestion(ctx context.Context, params acp.QuestionRequestParams) (*acp.QuestionResult, error) {
	asks := make([]func(context.Context) (*acp.QuestionResult, error), 0, 2)
	if m.primary != nil {
		asks = append(asks, func(ctx context.Context) (*acp.QuestionResult, error) {
			return m.primary.RequestQuestion(ctx, params)
		})
	}
	if m.chat != nil {
		asks = append(asks, func(ctx context.Context) (*acp.QuestionResult, error) {
			return m.chat.RequestQuestion(ctx, params)
		})
	}
	res, err := firstAnswer(ctx, session.AnsweredQuestion, asks...)
	if res != nil {
		return res, nil
	}
	if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
		return &acp.QuestionResult{}, err
	}

	return &acp.QuestionResult{}, nil
}

// firstAnswer runs the same prompt on every surface that can show it and keeps
// the first answer somebody gave. The prompts the answer did not come from are
// withdrawn through the cause of the shared context.
func firstAnswer[T any](ctx context.Context, real func(T) bool, asks ...func(context.Context) (T, error)) (T, error) {
	var zero T
	switch len(asks) {
	case 0:
		return zero, nil
	case 1:
		return asks[0](ctx)
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	type reply struct {
		value T
		err   error
	}
	replies := make(chan reply, len(asks))
	for _, ask := range asks {
		go func(ask func(context.Context) (T, error)) {
			value, err := ask(ctx)
			replies <- reply{value, err}
		}(ask)
	}
	var failure error
	for range asks {
		select {
		case got := <-replies:
			if real(got.value) {
				cancel(session.ErrAnsweredElsewhere)

				return got.value, got.err
			}
			if got.err != nil {
				failure = got.err
			}
		case <-ctx.Done():
			return zero, context.Cause(ctx)
		}
	}

	return zero, failure
}

var _ acp.UpdateSender = (*mirroredTurn)(nil)
