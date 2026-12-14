//go:build gateway || gateway.max

package max

// From an update to a turn: what the update is, whether it is addressed to the
// bot, who may talk to it, which session it belongs to. The bot itself is the
// Handler the poll loop hands updates to, so Start calls PollLoop(ctx, c, b).

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/EvilFreelancer/coddy-agent/external/gateway/access"
	"github.com/EvilFreelancer/coddy-agent/external/gateway/sessionstore"
	"github.com/EvilFreelancer/coddy-agent/internal/acp"
	"github.com/EvilFreelancer/coddy-agent/internal/config"
	"github.com/EvilFreelancer/coddy-agent/internal/session"
)

const (
	// turnTimeout bounds one turn of a chat message.
	turnTimeout = 10 * time.Minute
	// actionTimeout bounds one chat action. A message left unread, or a missing
	// "typing…", is a worse chat and never a failed turn: the call is given a
	// short rope and its refusal only reaches the log.
	actionTimeout = 5 * time.Second
	// typingInterval is how often the "typing…" hint is renewed. MAX shows it
	// for a few seconds, so a turn longer than that repeats it; the Telegram
	// adapter settled on the same four seconds.
	typingInterval = 4 * time.Second
	// noTextNote answers a message with nothing written in it.
	noTextNote = "Здесь я читаю только текст: сообщение без текста не передаётся. Напишите вопрос текстом."
)

// inbound is a message the bot will answer.
type inbound struct {
	chatID  int64
	userID  int64
	isGroup bool
	// userName is the card name the platform sent with the message. The agent
	// is told who writes (identity.go): a name and an id it can trust, instead
	// of guessing from the text and disclosing what it should not.
	userName string
	text     string
	command  string
	args     string
	images   []ImageAttachment
	// files are the attachments that are not pictures: documents, recordings
	// and videos. They are saved to the conversation's Max-in folder, so the
	// agent works with the file itself (incoming.go).
	files []InboundFile
	// parts counts the messages of MAX folded into this one: a person who
	// writes a line and then sends the picture it is about sends two, and they
	// run as one turn (burst.go).
	parts int

	// replyTo is the message the person answered, as the platform quoted it.
	// MAX sends it inside the reply itself, so it costs no request; until
	// 01.12.2026 the adapter did not read it and the agent answered a sentence
	// that seemed to come out of nowhere (replyquote.go).
	replyTo string
	// replyFiles are the attachments of the answered message. MAX sends them
	// inside the reply too, and until 05.12.2026 the adapter dropped them: an
	// answer to a picture arrived as an empty quotation and the agent had no way
	// to know which picture was meant (replyquote.go).
	replyFiles []InboundFile
	// replyImages are the pictures among those attachments, kept apart because
	// they are fetched and handed to the model as parts, not streamed to disk
	// like a document (media.go).
	replyImages []ImageAttachment
	// replyAttached counts the answered files that reached the disk, so the note
	// says plainly whether the agent holds the picture or only its name.
	replyAttached int
}

// Handle routes one update. It satisfies the Handler the poll loop hands
// updates to: a callback is answered, a created message becomes a session
// turn, everything else - an edit, a reaction - is ignored. The bot never
// answers itself: its own messages arrive back as updates, and are told apart
// by the is_bot flag of their sender.
func (b *Bot) Handle(ctx context.Context, u Update) error {
	if u.UpdateType == "" {
		// An update without a type cannot be answered, but staying silent about it
		// is what turned the voice message into a mystery: the raw body says what
		// actually arrived.
		b.log.Debug("max: update without a type", "raw", rawUpdate(u))

		return nil
	}
	switch u.UpdateType {
	case "message_callback":
		c := b.connectedClient()
		if c == nil {
			return nil
		}
		return b.HandleCallback(ctx, c, u)
	case "message_created":
		// De-duplicate by message id: MAX may deliver a message again after
		// a restart that stopped between reading the page and handling it,
		// and one message runs one turn. The id of a created message lives in
		// message.body.mid, which MessageKey reads, not in the update's own
		// message_id that MAX leaves for other update types.
		key := u.MessageKey()
		if key == "" {
			// MAX sent a created message with no id at all, and a voice message
			// arrives exactly like that: the person's speech was thrown away,
			// without an answer and without a word about why. The message is
			// handled anyway, named by what it does carry, and the raw update
			// goes to the log so its real shape stops being a guess.
			key = u.fallbackKey()
			b.log.Warn("max: message without an id", "key", key, "raw", rawUpdate(u))
			if key == "" {
				return nil
			}
		}
		if !b.seen.add(key) {
			return nil
		}
		return b.handleMessage(ctx, u)
	case "bot_added":
		return b.handleGroupEvent(ctx, u, "added")
	case "bot_removed":
		return b.handleGroupEvent(ctx, u, "removed")
	case "bot_admin_permissions_changed":
		return b.handleGroupEvent(ctx, u, "admin_permissions_changed")
	default:
		// A type this adapter does not answer. It is named here, with its raw
		// body, because the platform is free to send a message in more than one
		// update: a voice message came first as a message_created with an empty
		// body, and whatever should have followed it was hidden by a silent nil.
		b.log.Debug("max: update not handled", "update_type", u.UpdateType, "raw", rawUpdate(u))

		return nil
	}
}

// handleMessage turns one created message into an enqueued turn, or ignores it.
func (b *Bot) handleMessage(ctx context.Context, u Update) error {
	m, err := u.Body()
	if err != nil {
		return err
	}
	sender := u.From()
	if sender.IsBot {
		// Our own messages and other bots' are never answered.
		return nil
	}
	chatID := u.ChatID
	if chatID == 0 {
		chatID = m.Recipient.ChatID
	}
	userID := u.UserID
	if userID == 0 {
		userID = m.Sender.UserID
	}
	// MAX calls a direct chat "dialog"; anything else is a group or a channel,
	// where the bot answers only when it is meant to.
	isGroup := m.Recipient.ChatType != "dialog"

	if !b.allowed(chatID, userID, isGroup) {
		return nil
	}
	// The second tick on the person's own message. MAX shows it only when the
	// bot says it has read the chat, and the bot never said so: every message
	// to it stayed single-ticked, which reads as "delivered and forgotten". It
	// goes out before the burst wait, so "дошло" is answered at once rather
	// than three seconds later - and in the background, because the client
	// paces its writes and a hint must never hold up the intake.
	go b.markSeen(context.WithoutCancel(ctx), chatID)
	b.log.Debug("max: update",
		"kind", "message",
		"user", userID,
		"chat", chatID,
		"is_group", isGroup,
		"text_len", len(m.Body.Text),
	)

	text := strings.TrimSpace(dropInvisible(m.Body.Text))
	images, imgErr := m.ImageAttachments()
	if imgErr != nil {
		b.log.Debug("max: update has malformed attachments", "err", imgErr,
			"user", userID, "chat", chatID)
	}
	files, fileErr := m.InboundFiles()
	if fileErr != nil {
		b.log.Debug("max: update has malformed attachments", "err", fileErr,
			"user", userID, "chat", chatID)
	}
	quote := m.ReplyTo()
	in := inbound{chatID: chatID, userID: userID, isGroup: isGroup, userName: sender.DisplayName(),
		text: text, images: images, files: files, parts: 1,
		replyTo: strings.TrimSpace(quote.Text)}
	if quoted, qErr := quote.InboundFiles(); qErr == nil {
		in.replyFiles = quoted
	} else {
		b.log.Debug("max: the answered message has a malformed attachment", "err", qErr,
			"chat", chatID, "user", userID)
	}
	if pictures, qErr := quote.ImageAttachments(); qErr == nil {
		in.replyImages = pictures
	} else {
		b.log.Debug("max: the answered message has a malformed picture", "err", qErr,
			"chat", chatID, "user", userID)
	}
	if in.replyTo != "" || len(in.replyFiles) > 0 {
		// The fact is written down, the quotation itself is not: a reply to a
		// long message would put a page in the log for every answer.
		b.log.Debug("max: the message answers another one",
			"chat", chatID, "user", userID, "runes", len([]rune(in.replyTo)),
			"files", len(in.replyFiles))
	}
	in.command, in.args = parseCommand(text)
	if in.command != "" && !knownCommand(in.command) {
		// A slash-word we do not know is somebody else's command, and silence is
		// the right answer to a bot - bots were let go above. From a person it is
		// a question that happens to quote a line beginning with a slash: dropping
		// it left them with nothing at all, neither an answer nor a word about
		// why. Such a message goes to the agent the way it was written.
		b.log.Debug("max: not a gateway command, the message goes to the agent as text",
			"command", in.command, "user", userID, "chat", chatID)
		in.command, in.args = "", ""
	}

	isolation := access.EffectiveIsolation(chatID, b.cfg)
	key := sessionstore.SessionKey(adapterName, chatID, userID, isolation, isGroup)
	// The chat id a key is written in, kept for the "typing…" hint of a turn
	// started on another surface (mirror.go): that hint travels to a chat id,
	// which a private conversation's key does not carry.
	b.rememberChatID(key, chatID)
	// A prompt that asked for a written answer takes the next text of this chat:
	// the person pressed "Свой ответ" and the card says so. A command is never an
	// answer - it runs as itself and the wait ends - and a message that carries no
	// text leaves the wait standing and says again what is expected.
	if b.asked.armed(userID) {
		switch {
		case in.command != "":
			b.asked.disarm(userID)
		case text == "":
			b.log.Warn("max: written answer still awaited", "user", userID, "chat", chatID)
			b.reply(ctx, in, customAnswerNote)

			return nil
		case b.asked.write(userID, text):
			b.log.Debug("max: written answer taken", "user", userID, "chat", chatID, "len", len(text))

			return nil
		}
	}
	// /stop is answered on intake, before the burst wait and before the queue:
	// it ends the turn in flight, and joining that queue would defeat it
	// (stop.go).
	if in.command == "stop" {
		b.bursts().flushKey(key)
		b.handleStop(ctx, in, key)

		return nil
	}
	// A command is answered at once - the person expects the menu, not a wait -
	// but whatever the chat held so far goes first, so the order of what was
	// written stays the order of what is answered.
	if in.command != "" {
		b.bursts().flushKey(key)
		b.deliver(ctx, in, key)
		return nil
	}
	// Everything else waits a moment for the rest of its burst: a line and the
	// picture it is about are two messages of MAX, and one question (burst.go).
	b.bursts().add(ctx, in, key)
	return nil
}

// deliver hands one message, or the burst that completed it, to the worker of
// its session, and tells the person when the queue is full.
func (b *Bot) deliver(ctx context.Context, in inbound, key string) {
	if in.parts > 1 {
		b.log.Debug("max: burst merged", "parts", in.parts, "images", len(in.images), "key", key)
	}
	accepted, queued := b.enqueue(b.turnContext(ctx), in, key)
	if !accepted {
		// The bot is stopping: the message stays in the stream for the next
		// process, since the cursor still stands before it.
		return
	}
	if !queued {
		b.log.Debug("max: update rejected", "reason", "worker queue full", "key", key, "cap", workerQueueCap)
		b.reply(ctx, in, "Слишком много сообщений ждут ответа; это я не взял. Пришлите ещё раз, когда отвечу.")
	}
}

// allowed applies the access level and the admin-only isolation of the chat.
func (b *Bot) allowed(chatID, userID int64, isGroup bool) bool {
	// The chat comes before the person. Whether the bot takes part in this group
	// at all is a question about the chat, and a group the configuration does not
	// name - or names without a path and an access level - is one it does not
	// answer in. Said once per chat in the log, not once per message.
	if isGroup && b.groups != nil {
		if err := b.groups.Admit(chatID); err != nil {
			if b.groups.reportOnce(chatID) {
				b.log.Warn("max: group not answered", "chat", chatID, "user", userID, "reason", err.Error())
			} else {
				b.log.Debug("max: group not answered", "chat", chatID, "user", userID, "reason", err.Error())
			}

			return false
		}
	}
	level := access.EffectiveAccess(chatID, b.cfg)
	if !access.CanAccess(userID, level, b.cfg) {
		b.log.Debug("max: update ignored", "reason", "access denied", "user", userID, "chat", chatID)
		return false
	}
	if isGroup && access.EffectiveIsolation(chatID, b.cfg) == config.IsolationAdmin && !b.cfg.IsAdmin(userID) {
		b.log.Debug("max: update ignored", "reason", "admin-only chat", "user", userID, "chat", chatID)
		return false
	}
	return true
}

// markSeen tells MAX the chat has been read, and the person's own message turns
// from one tick into two - the only "your message reached me" the platform
// shows without a line of its own in the chat. Best effort: a chat left unread
// is a worse chat, never a failed turn.
func (b *Bot) markSeen(ctx context.Context, chatID int64) {
	if c := b.connectedClient(); c != nil {
		b.sendAction(ctx, c, chatID, ActionMarkSeen)
	}
}

// typingKeepAlive renews the "typing…" hint until the returned stop is called
// or the turn's context ends: MAX shows the action for a few seconds and a turn
// lasts minutes. The first action goes out at once, so the chat answers the
// person's message before the first word of the answer exists.
func (b *Bot) typingKeepAlive(ctx context.Context, chatID int64) (stop func()) {
	c := b.connectedClient()
	if c == nil {
		return func() {}
	}
	// The hint's own context, so stopping cancels a send that is already
	// waiting its turn in the client's pacer instead of landing after the turn.
	tctx, cancel := context.WithCancel(ctx)
	b.sendAction(tctx, c, chatID, ActionTyping)
	every := b.typingEvery
	if every <= 0 {
		every = typingInterval
	}
	go func() {
		ticker := time.NewTicker(every)
		defer ticker.Stop()
		for {
			select {
			case <-tctx.Done():
				return
			case <-ticker.C:
				b.sendAction(tctx, c, chatID, ActionTyping)
			}
		}
	}()
	var once sync.Once

	return func() { once.Do(cancel) }
}

// sendAction posts one chat action, best effort and bounded: a refused hint is
// a line in the log, and nobody loses an answer over it.
func (b *Bot) sendAction(ctx context.Context, c *Client, chatID int64, action string) {
	actx, cancel := context.WithTimeout(ctx, actionTimeout)
	defer cancel()
	if err := c.SendAction(actx, chatID, action); err != nil {
		b.log.Debug("max: chat action", "action", action, "chat", chatID, "err", err)
	}
}

// enqueue hands a message to the worker of its session key, so one session
// runs one turn at a time. It reports false when the bot is stopping: the
// message then stays in the stream for the next process. A queued message
// counts as in flight from here.
func (b *Bot) enqueue(ctx context.Context, in inbound, key string) (accepted, queued bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.stopping {
		return false, false
	}
	ch, ok := b.workers[key]
	if !ok {
		ch = make(chan workerJob, workerQueueCap)
		b.workers[key] = ch
		go b.sessionWorker(ctx, ch)
	}
	b.inFlight.Add(1)
	select {
	case ch <- workerJob{in: in, key: key}:
		return true, true
	default:
		b.inFlight.Done()
		return true, false
	}
}

func (b *Bot) sessionWorker(ctx context.Context, ch chan workerJob) {
	for {
		select {
		case job := <-ch:
			b.processMessage(ctx, job.in, job.key)
			b.inFlight.Done()
		case <-ctx.Done():
			// The stop waited as long as it could: what is still queued is
			// let go, and no longer counted.
			for {
				select {
				case <-ch:
					b.inFlight.Done()
				default:
					return
				}
			}
		}
	}
}

// processMessage runs the turn of one message in the worker of its session key.
func (b *Bot) processMessage(ctx context.Context, in inbound, key string) {
	c := b.connectedClient()
	if c == nil {
		return
	}
	text := in.text
	hasImages := len(in.images) > 0
	if text == "" && !hasImages && len(in.files) == 0 {
		b.reply(ctx, in, noTextNote)
		return
	}
	// A group shares the bot with many people: what changes the session's
	// settings, or replaces the conversation, is the admins' to do. Two of
	// those are the admins' in a personal chat as well - the model a session
	// runs on and the act of throwing a conversation away - because the plain
	// user's own chat was the one door left open (29.10.2026).
	if changesSettings(in.command) && !b.cfg.IsAdmin(in.userID) && (in.isGroup || adminEverywhere(in.command)) {
		b.log.Debug("max: update refused", "reason", "settings are admin-only", "command", in.command, "user", in.userID, "chat", in.chatID)
		b.reply(ctx, in, adminOnlyNote)
		return
	}
	switch in.command {
	case "clear":
		oldID := b.store.Get(key)
		newID := b.store.Reset(key)
		b.runner.ForgetLiveSession(oldID)
		b.reply(ctx, in, "Начата новая беседа.")
		b.log.Info("max: session cleared", "old", oldID, "new", newID, "user", in.userID)
		return
	case "start":
		b.reply(ctx, in, "Привет! Пришлите вопрос или задачу; /help покажет команды.")
		return
	case "help":
		b.reply(ctx, in, b.helpText())
		return
	case "model":
		if in.args == "" {
			b.handleModelCommand(ctx, in, key)
			return
		}
	case "context":
		b.handleContextCommand(ctx, in, key)
		return
	case "resume":
		// Reading the list of the bot's other conversations and moving the
		// chat to one of them is the admins' call on every surface. A direct
		// chat is not a safe place for it either: the list holds every session
		// the bot has, listed by its title, and a chat bound to somebody
		// else's session shows their history from the next turn on. Until the
		// list is filtered by its owner, the command stays with the admins.
		if !b.cfg.IsAdmin(in.userID) {
			b.log.Debug("max: update refused", "reason", "resume is admin-only", "user", in.userID, "chat", in.chatID)
			b.reply(ctx, in, resumeOnlyNote)
			return
		}
		b.handleResume(ctx, in, key, in.args)
		return
	}
	// A typed "/model <id>" is a session-scoped pick on this surface: the
	// gateway remembers it, since the remembered model is what every fresh
	// conversation of the bot starts on.
	if line, err := session.ParseSettingsCommands(text); err == nil && line.Session.Model != nil && b.cfg.IsAdmin(in.userID) {
		if id := strings.TrimSpace(*line.Session.Model); b.runner.Cfg().FindModelEntry(id) != nil {
			b.store.SetLastModel(id)
		}
	}

	tctx, cancel := context.WithTimeout(ctx, turnTimeout)
	defer cancel()
	// The turn is on record by its session key, so /stop ends it from the intake
	// path of another goroutine instead of waiting behind it (stop.go).
	b.registerTurn(key, cancel)
	defer b.unregisterTurn(key)
	// "typing…" while this turn runs, renewed for as long as it takes: without
	// it the chat is silent from the person's message to the first word of the
	// answer, which is most of a slow turn.
	stopTyping := b.typingKeepAlive(tctx, in.chatID)
	defer stopTyping()
	// Where this turn works: the gateway's own directory in a direct chat, the
	// group's configured one in a group. A group whose directory is gone does
	// not work at all, and the chat itself is told nothing - the admins are, at
	// most once an hour, because a broken path is their file to fix.
	dir, promised, dirErr := b.turnDir(tctx, in.chatID, in.isGroup)
	if dirErr != nil {
		b.log.Warn("max: group directory", "err", dirErr, "chat", in.chatID, "user", in.userID)
		return
	}
	st, err := b.ensureSession(tctx, key, dir, promised)
	if err != nil {
		b.log.Warn("max: ensure session", "err", err)
		b.reply(ctx, in, "Не удалось начать беседу: "+err.Error())
		return
	}

	// Pictures need a multimodal model. If the current model is not one,
	// tell the person and do not run a turn.
	if hasImages {
		cfg := b.runner.Cfg()
		model := st.EffectiveModelID(cfg)
		entry := cfg.FindModelEntry(model)
		if entry == nil || !entry.Multimodal {
			b.log.Debug("max: image rejected by model", "model", model, "user", in.userID, "chat", in.chatID)
			b.reply(ctx, in, multimodalNote(model))
			return
		}
	}

	sender := b.newSender(tctx, c, b.answerTarget(in))
	// The conversation this turn belongs to, on the sender itself: the core
	// wraps the sender for the other surfaces, and the mirror (mirror.go) can
	// only tell its own turn from a stranger's by this record.
	sender.turnSession = st.GetID()
	// A turn in flight is on record, so a switch of the chat can stop it from
	// writing where it no longer belongs (resume.go, bot.go: detachChat).
	b.trackSender(sender)
	defer b.untrackSender(sender)
	// The chat's own session, so the pictures its agent reads are shown here
	// (pictures.go); a subagent's calls belong to another session.
	sender.pictures = st
	sender.files = st
	// Somebody who is not the bot's admin gets the conversation and nothing
	// that changes the agent: the turn refuses the tools that would, and the
	// chat approves nothing it is asked about.
	var restriction *session.TurnRestriction
	if !b.cfg.IsAdmin(in.userID) {
		restriction = access.NonAdminTurn()
		sender.refuseApprovals = true
		// The journal says whose turn this is and what it may do, so a refusal
		// later in the same turn has a context to be read in.
		b.log.Info("max: non-admin turn", "chat", in.chatID, "user", in.userID,
			"note", "reading inside the chat's workspace only, approvals refused")
	}
	// Anything else in this process that can show a session follows along;
	// permission prompts and questions stay with the chat.
	mirrored, releaseMirror := session.Mirror(b.mirror, st.GetID(), sender)
	defer releaseMirror()

	cwd := st.GetCWD()
	if cwd == "" {
		cwd = b.cwd
	}
	// Every attachment a person sent lands in this conversation's Max-in folder.
	// A picture is saved from the bytes the model gets, so it is not fetched
	// twice; documents, recordings and videos are streamed to disk
	// (incoming.go). The agent then works with the file, not with a promise.
	var imageParts []acp.ImagePartRef
	var saved []savedFile
	if hasImages {
		images, failed, err := b.downloadImages(tctx, in.images)
		if err != nil {
			b.log.Warn("max: image download failed", "file", failed, "err", err, "session", st.GetID(), "user", in.userID, "chat", in.chatID)
			b.reply(ctx, in, "Не удалось скачать "+failed+" из МАКСа; пришлите ещё раз.")
			return
		}
		for _, img := range images {
			imageParts = append(imageParts, img.Part)
			got, saveErr := b.saveIncoming(cwd, "image", img.Name, img.Data)
			if saveErr != nil {
				b.log.Warn("max: incoming picture not saved", "name", img.Name, "err", saveErr)
				b.reply(ctx, in, "Снимок «"+img.Name+"» не сохранён: "+saveErr.Error()+".")
				continue
			}
			saved = append(saved, got)
		}
	}
	if len(in.files) > 0 && cwd != "" {
		got, refusals := b.receiveFiles(tctx, cwd, in.files)
		saved = append(saved, got...)
		for _, note := range refusals {
			b.reply(ctx, in, "⚠️ "+note)
		}
	}
	// The message the person answered may carry a picture of its own, and MAX
	// sends it inside the reply. Without fetching it the agent is told that the
	// quotation is empty and cannot know which picture the person means - the
	// case reported on 05.12.2026, when a reply to one photograph arrived as two
	// other photographs and a sentence (replyquote.go).
	var quotedSaved []savedFile
	if len(in.replyFiles) > 0 && cwd != "" {
		if len(in.replyImages) > 0 {
			pictures, failed, err := b.downloadImages(tctx, in.replyImages)
			if err != nil {
				// A quotation is worth a warning, not a dead turn: the person's
				// own words still reach the agent.
				b.log.Warn("max: the answered picture is not fetchable", "file", failed, "err", err,
					"session", st.GetID(), "chat", in.chatID)
			}
			for _, img := range pictures {
				imageParts = append(imageParts, img.Part)
				got, saveErr := b.saveIncoming(cwd, "image", img.Name, img.Data)
				if saveErr != nil {
					b.log.Warn("max: the answered picture not saved", "name", img.Name, "err", saveErr)
					continue
				}
				quotedSaved = append(quotedSaved, got)
			}
		}
		var quotedRest []InboundFile
		for _, f := range in.replyFiles {
			if f.Kind != "image" {
				quotedRest = append(quotedRest, f)
			}
		}
		if len(quotedRest) > 0 {
			got, refusals := b.receiveFiles(tctx, cwd, quotedRest)
			quotedSaved = append(quotedSaved, got...)
			for _, note := range refusals {
				b.reply(ctx, in, "⚠️ "+note)
			}
		}
	}
	if cwd == "" && (hasImages || len(in.files) > 0) {
		// Nothing to attach the file to: a conversation without a working
		// directory has nowhere to keep it, and writing beside the gateway
		// itself would leave it in the program's own tree.
		b.log.Warn("max: incoming files not saved, the session has no working directory",
			"session", st.GetID(), "images", len(in.images), "files", len(in.files))
	}
	text += incomingBlock(saved)
	text += quotedBlock(quotedSaved)
	// The note is built after the files, so it tells the truth about whether the
	// answered picture is in hand or only named.
	in.replyAttached = len(quotedSaved)

	params := acp.SessionPromptParams{
		SessionID:  st.GetID(),
		Prompt:     []acp.ContentBlock{{Type: "text", Text: text}},
		ImageParts: imageParts,
	}
	opts := &session.PromptRunOpts{
		SkipUsagePublish:    true,
		SurfaceSystemPrompt: surfaceSystemPrompt() + b.identityNote(in) + b.replyNote(in),
		Restriction:         restriction,
	}
	result, err := b.runTurn(tctx, params, mirrored, opts, func() {
		b.log.Info("max: message kept while the session is busy",
			"session", st.GetID(), "user", in.userID, "chat", in.chatID)
		b.reply(ctx, in, b.waitNote(st.GetID()))
	})
	sender.Flush()

	if err != nil {
		// The wait ran out, which now takes half an hour: the message was never
		// run, and saying so plainly is the least a person deserves - the
		// internals of the error are not an answer.
		if errors.Is(err, session.ErrSessionTurnBusy) {
			b.log.Warn("max: the previous turn still holds the session", "session", st.GetID(), "user", in.userID)
			b.reply(ctx, in, busyNote)
			return
		}
		// The turn ran and produced messages, whatever ended it: the person with
		// /stop, a timeout, a provider failure. They belong to this turn and are
		// not somebody's background answer, so the watcher must look past them -
		// until 12.12.2026 only the successful path marked the end, and a /stop on
		// the lab stand posted six draft lines of the stopped turn into the chat
		// (chatwatch.go, postToChats).
		b.markTurnEnd(st.GetID())
		stopReason := ""
		if result != nil {
			stopReason = string(result.StopReason)
		}
		if b.personStopped(key) {
			// The person ended this turn with /stop, so an interrupted generation
			// is exactly what they asked for: the core's wording for it belongs in
			// the log, while the chat already has the stop confirmation (stop.go).
			b.log.Info("max: turn ended by the person", "err", err, "session", st.GetID(), "stop_reason", stopReason)

			return
		}
		b.log.Warn("max: agent error", "err", err, "session", st.GetID(), "stop_reason", stopReason)
		b.reply(ctx, in, "Ошибка агента: "+err.Error())
		return
	}
	b.log.Debug("max: agent turn done", "session", st.GetID())
	// Everything this conversation holds now was delivered by this turn, one
	// line at a time. The mark keeps the watcher from sending it again as one
	// block (chatwatch.go).
	b.markTurnEnd(st.GetID())
	if result != nil && result.StopNotice != "" {
		b.reply(ctx, in, result.StopNotice)
	}
}

// The turns of one session are serialized, so a message that arrives while the
// previous turn is still running waits for its place in the queue instead of
// failing at once. The wait lasts as long as the other turn does - a turn of the
// browser can run for half an hour, and a wait measured in seconds dropped the
// message of a person who had every right to be heard (29.10, 02.11).
var (
	// turnBusyWait bounds how long a message waits for the previous turn. It is
	// the backstop of a stuck session, not the length of a normal turn.
	turnBusyWait = 30 * time.Minute
	// turnBusyPause is the first gap between two attempts; it doubles up to
	// turnBusyPauseMax, so half an hour of waiting does not cost a line a second.
	turnBusyPause = time.Second
	// turnBusyPauseMax caps the gap between attempts.
	turnBusyPauseMax = 5 * time.Second
	// busyQuiet is how long a wait stays silent before the chat is told the
	// message was taken: half a second of waiting needs no promise.
	busyQuiet = 2 * time.Second
)

// busyNote is what a person is told when the wait ran out and the message was
// never run: it says plainly that nothing happened, so nobody waits for an
// answer that will not come.
const busyNote = "Не дождался: беседа так и занята, сообщение не выполнено. Пришлите его ещё раз позже."

// waitNote is the promise a chat gets while its message waits for somebody else's
// turn: the message is kept, and it runs by itself once the session is free. A
// session standing on a question is not working, and saying "work is going on"
// there would hide the only thing the person has to do.
func (b *Bot) waitNote(sessionID string) string {
	if _, waiting := session.WaitingQuestionOf(sessionID); waiting {
		return "⏳ Принял. Беседа ждёт вашего ответа на вопрос — как ответите, сразу продолжу."
	}

	return "⏳ Принял. В беседе идёт работа — выполню, как только она закончится. Присылать заново не нужно."
}

// runTurn runs one turn, waiting out a session whose previous turn has not
// finished yet.
func (b *Bot) runTurn(ctx context.Context, params acp.SessionPromptParams, sender acp.UpdateSender, opts *session.PromptRunOpts, onBusy func()) (*acp.SessionPromptResult, error) {
	start := time.Now()
	deadline := start.Add(turnBusyWait)
	pause := turnBusyPause
	told := false
	lastLog := start
	for {
		result, err := b.runner.HandleSessionPromptWithSender(ctx, params, sender, opts)
		if err == nil || !errors.Is(err, session.ErrSessionTurnBusy) {
			return result, err
		}
		now := time.Now()
		if !told && now.Sub(start) >= busyQuiet {
			// The message is kept, not lost, so the person is told it was taken.
			// The promise comes after a short silence: a second of waiting needs
			// no words, and a promise per message would flood the chat.
			told = true
			if onBusy != nil {
				onBusy()
			}
		}
		if !now.Before(deadline) {
			return result, err
		}
		if now.Sub(lastLog) >= turnBusyPauseMax {
			lastLog = now
			b.log.Debug("max: turn waits for the previous one",
				"session", params.SessionID, "waited", now.Sub(start).Round(time.Second).String())
		}
		select {
		case <-ctx.Done():
			return result, ctx.Err()
		case <-time.After(pause):
		}
		if pause < turnBusyPauseMax {
			pause *= 2
		}
	}
}

// answerTarget is where the answer to in goes.
func (b *Bot) answerTarget(in inbound) Target {
	if in.isGroup {
		return Target{ChatID: in.chatID}
	}
	return Target{UserID: in.userID}
}

// reply posts a short service message into the chat the message came from.
func (b *Bot) reply(ctx context.Context, in inbound, text string) {
	c := b.connectedClient()
	if c == nil {
		return
	}
	if _, err := c.Send(ctx, Outgoing{Target: b.answerTarget(in), Text: text}); err != nil {
		b.log.Warn("max: reply not delivered", "err", err, "target", b.answerTarget(in))
	}
}

// turnDir is the directory a turn works in, and whether the chat actually
// promises it. A group's workspace is promised by the admin who set it, so a
// conversation living elsewhere has to give way to it. The gateway's own
// directory is promised by nobody: it is only where a new conversation starts,
// while a conversation that already exists keeps the directory it was created
// in - which is exactly what /resume relies on. On 25.11.2026 the default was
// enforced like a promise, so every switch to a conversation in another
// directory was replaced by an empty one about twenty seconds later, and
// /context then truthfully reported nothing to show.
func (b *Bot) turnDir(ctx context.Context, chatID int64, isGroup bool) (dir string, promised bool, err error) {
	if !isGroup || b.groups == nil {
		return b.cwd, false, nil
	}
	dir, notice, err := b.groups.Workspace(chatID)
	if notice != "" {
		b.notifyAdmins(ctx, notice)
	}
	if err != nil {
		return "", false, err
	}

	return dir, true, nil
}

// ensureSession gets or creates the session for key in dir. A conversation this
// gateway starts is stamped with where it came from.
//
// A session keeps the directory it was created in, so a chat that ends up in
// another directory gets a session of its own: the old one stays on disk and
// stays readable in the web interface, and nothing is thrown away to change a
// path. That replacement happens only when the chat promises the directory
// (promised): a chat that merely has a default one keeps whatever conversation
// it was given, so /resume is never undone by our own bookkeeping.
func (b *Bot) ensureSession(ctx context.Context, key, dir string, promised bool) (*session.State, error) {
	fresh := b.store.Peek(key) == ""
	st, err := b.runner.EnsureHTTPSession(ctx, b.store.Get(key), dir)
	if err != nil {
		return nil, err
	}
	if promised && dir != "" && st.GetCWD() != dir {
		old := b.store.Get(key)
		b.store.Reset(key)
		b.runner.ForgetLiveSession(old)
		b.log.Info("max: session moved to the chat's directory", "key", key, "old", old, "dir", dir)
		if st, err = b.runner.EnsureHTTPSession(ctx, b.store.Get(key), dir); err != nil {
			return nil, err
		}
		fresh = true
	}
	if fresh {
		st.SetOrigin(session.GatewayOrigin(adapterName))
	}
	b.applyInitialModel(ctx, st)
	// This conversation is held by a chat from now on, so an answer written by
	// a turn no chat started has somewhere to go (chatwatch.go).
	b.armWatcher(b.watchContext(), st.GetID())

	return st, nil
}

// applyInitialModel stamps the gateway's own model on a session that is just
// beginning: the model last picked on this surface, or the alphabetically
// first configured one. A session that already chose keeps its model.
func (b *Bot) applyInitialModel(ctx context.Context, st *session.State) {
	if st == nil || st.GetSelectedModelID() != "" || len(st.GetMessages()) != 0 {
		return
	}
	cfg := b.runner.Cfg()
	initial := cfg.FirstModelID()
	if last := b.store.LastModel(); cfg.FindModelEntry(last) != nil {
		initial = last
	}
	if initial == "" || initial == st.EffectiveModelID(cfg) {
		return
	}
	if _, err := b.runner.HandleSessionSetConfigOption(ctx, acp.SessionSetConfigOptionParams{
		SessionID: st.GetID(), ConfigID: "model", Value: initial,
	}); err != nil {
		b.log.Warn("max: initial model", "err", err, "session", st.GetID(), "model", initial)
	}
}

// seenIDs remembers recently handled message ids, so a message MAX delivered
// twice runs one turn.
// logRawRunes is how much of an unidentified update reaches the log: enough to
// see the shape of it, short enough to stay one readable line.
const logRawRunes = 600

// rawUpdate is the update as it came off the wire, cut to a readable length. The
// bytes kept at parse time are preferred: marshalling our own struct back would
// hide a field the struct does not name.
func rawUpdate(u Update) string {
	if len(u.wire) > 0 {
		return shortenRunes(string(u.wire), logRawRunes)
	}
	raw, err := json.Marshal(u)
	if err != nil {
		return "не разобрать"
	}

	return shortenRunes(string(raw), logRawRunes)
}

type seenIDs struct {
	mu    sync.Mutex
	limit int
	set   map[string]bool
	order []string
}

func newSeenIDs(limit int) *seenIDs {
	return &seenIDs{limit: limit, set: make(map[string]bool)}
}

// add records id and reports whether it was new.
func (s *seenIDs) add(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.set[id] {
		return false
	}
	s.set[id] = true
	s.order = append(s.order, id)
	if len(s.order) > s.limit {
		delete(s.set, s.order[0])
		s.order = s.order[1:]
	}
	return true
}

// What this adapter tells the model about answering into a MAX chat: a system
// prompt block for the length of one turn (session.PromptRunOpts
// .SurfaceSystemPrompt), never a line added to what the person wrote, so the
// transcript reads the same from every surface.
const maxGuidance = "## Answering in a MAX chat\n\n" +
	"This conversation reaches the person through MAX, a messenger that shows plain text. Write the answer for a chat.\n\n" +
	"- a chat is a narrow column: answer in a few short paragraphs and put the thing that was asked for first;\n" +
	"- plain text renders as sent: keep lists short and code blocks small.\n\n" +
	"None of this is visible to the person, and nothing about it belongs in the answer itself."

// surfaceSystemPrompt is what the gateway hands the session for one turn.
func surfaceSystemPrompt() string { return maxGuidance }
