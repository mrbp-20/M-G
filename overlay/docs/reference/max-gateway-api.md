# The MAX gateway adapter: a reference by file

Generated from the code itself by `scripts/gen-max-api-reference.py`: every type and function of the adapter with the comment that stands above it, grouped by the file it lives in. The comments are the source of truth and stay as written there; this file only collects them. Regenerate after changing the adapter rather than editing it by hand.

Reading order for a newcomer: `bot.go` (the adapter and its settings), `dispatch.go` (what happens to an incoming message), `sender.go` (what the chat sees), then `documents.go` and `pictures.go` (files and pictures), `incoming.go` (files the person sends), `client.go` (the API), and `model.go` (the wire types).

29 files, 54 types, 380 functions; 401 of 434 carry a description in the code.

## Contents

- [external/gateway/max/bot.go](#externalgatewaymaxbotgo) — 3 types, 18 functions
- [external/gateway/max/burst.go](#externalgatewaymaxburstgo) — 2 types, 6 functions
- [external/gateway/max/chatwatch.go](#externalgatewaymaxchatwatchgo) — 2 types, 16 functions
- [external/gateway/max/client.go](#externalgatewaymaxclientgo) — 5 types, 35 functions
- [external/gateway/max/commands.go](#externalgatewaymaxcommandsgo) — 1 types, 22 functions
- [external/gateway/max/commands_menu.go](#externalgatewaymaxcommands_menugo) — 1 types, 2 functions
- [external/gateway/max/dedupe.go](#externalgatewaymaxdedupego) — 1 types, 3 functions
- [external/gateway/max/delivery.go](#externalgatewaymaxdeliverygo) — 0 types, 4 functions
- [external/gateway/max/dispatch.go](#externalgatewaymaxdispatchgo) — 2 types, 21 functions
- [external/gateway/max/documents.go](#externalgatewaymaxdocumentsgo) — 1 types, 16 functions
- [external/gateway/max/groups.go](#externalgatewaymaxgroupsgo) — 1 types, 17 functions
- [external/gateway/max/groups_stub.go](#externalgatewaymaxgroups_stubgo) — 1 types, 8 functions
- [external/gateway/max/history.go](#externalgatewaymaxhistorygo) — 1 types, 14 functions
- [external/gateway/max/identity.go](#externalgatewaymaxidentitygo) — 0 types, 1 functions
- [external/gateway/max/incoming.go](#externalgatewaymaxincominggo) — 1 types, 19 functions
- [external/gateway/max/lateanswer.go](#externalgatewaymaxlateanswergo) — 0 types, 1 functions
- [external/gateway/max/media.go](#externalgatewaymaxmediago) — 2 types, 10 functions
- [external/gateway/max/mirror.go](#externalgatewaymaxmirrorgo) — 1 types, 16 functions
- [external/gateway/max/model.go](#externalgatewaymaxmodelgo) — 14 types, 15 functions
- [external/gateway/max/nopreview.go](#externalgatewaymaxnopreviewgo) — 0 types, 2 functions
- [external/gateway/max/outbox.go](#externalgatewaymaxoutboxgo) — 2 types, 9 functions
- [external/gateway/max/pictures.go](#externalgatewaymaxpicturesgo) — 1 types, 3 functions
- [external/gateway/max/poll.go](#externalgatewaymaxpollgo) — 1 types, 3 functions
- [external/gateway/max/reask.go](#externalgatewaymaxreaskgo) — 0 types, 5 functions
- [external/gateway/max/replyquote.go](#externalgatewaymaxreplyquotego) — 0 types, 4 functions
- [external/gateway/max/resume.go](#externalgatewaymaxresumego) — 4 types, 25 functions
- [external/gateway/max/sender.go](#externalgatewaymaxsendergo) — 4 types, 50 functions
- [external/gateway/max/stop.go](#externalgatewaymaxstopgo) — 0 types, 10 functions
- [external/gateway/max/tooldetails.go](#externalgatewaymaxtooldetailsgo) — 3 types, 25 functions

## external/gateway/max/bot.go

### Types

- `type SessionRunner interface` — SessionRunner is what the bot needs from the session manager; session.Manager satisfies it.
- `type Bot struct` — Bot is the MAX gateway adapter: the bot's settings, the connection it makes at Start, and the dispatch of incoming updates into Coddy sessions. Name and Start are the whole of gateway.Adapter, satisfied structurally - importing external/gateway here would be a cycle, since that package builds this one in serve_max.go.
- `type workerJob struct` — _no description in the code_

### Functions

- `func (b *Bot) trackSender(s *Sender)` — trackSender remembers a turn in flight.
- `func (b *Bot) untrackSender(s *Sender)` — untrackSender forgets a turn that ended.
- `func (b *Bot) ownTurn(sessionID string) bool` — ownTurn reports whether a turn this bot started is running in the session. The mirror reads it instead of the sender's type: the core hands the mirror a wrapper, and a wrapper of our own turn is still our own turn (mirror.go).
- `func (b *Bot) detachChat(chat Target, keep string) int` — detachChat stops the turns of a chat that no longer owns them: after a switch to another conversation they keep running in their own sessions, where the web UI still shows them, but they stop writing into the chat. Only a document still goes out, because it was asked for here (documents.go).
- `func New(cfg *config.MaxGatewayConfig, runner SessionRunner, cwd string, log *slog.Logger, storePath, cursorPath string, mirror session.TurnMirror) *Bot` — New returns a MAX adapter reading cfg, keeping its poll marker in cursorPath and the chat-to-session map in storePath; "" for either keeps it in memory only. The logger is expected to be tagged with the gateway.max component, which serve_max.go does.
- `func (b *Bot) notifyAdmins(ctx context.Context, text string)` — notifyAdmins sends one message to every admin of the bot, each in their own chat. One admin's failure does not stop the others, and a failure is said in the log rather than swallowed.
- `func (b *Bot) reportGroupProblems(ctx context.Context)` — reportGroupProblems says once, at startup, which group entries cannot be used and why. Those groups stay unanswered; everything else works.
- `func (b *Bot) Name() string { return "max" }` — Name satisfies gateway.Adapter.
- `func (b *Bot) apiBaseURL() string` — apiBaseURL is the API root this bot talks to: CODDY_MAX_API_BASE when set, the v2 host otherwise.
- `func (b *Bot) Start(ctx context.Context) error` — Start connects to the MAX Bot API and runs the update loop until ctx is cancelled. The loop hands every update to the bot itself, which turns a message into a session turn and a callback into the answer of a waiting prompt.
- `func (b *Bot) setClient(c *Client)` — setClient records the client of a running bot; nil means the bot stopped.
- `func (b *Bot) connectedClient() *Client` — connectedClient is the client of a running bot, nil when stopped.
- `func (b *Bot) bursts() *burstBuffer` — bursts is the buffer of open message bursts, built on first use (burst.go).
- `func (b *Bot) turnContext(ctx context.Context) context.Context` — turnContext is the context turns run under: the start's context without its cancellation, so a stop ends intake before it ends generation.
- `func (b *Bot) watchContext() context.Context` — watchContext is the context the conversation watchers live in (chatwatch.go). A bot that never started - a test, mostly - has none, and a background context is the fair stand-in there.
- `func (b *Bot) drain()` — _no description in the code_
- `func withRootCA(hc *http.Client, path string) (*http.Client, error)` — withRootCA returns a client that trusts the certificates of the PEM bundle at path in addition to the system store - a national root is an addition to it, not a replacement. The client given is copied, never modified in place: BuildHTTPClient answers "inherit" with http.DefaultClient itself, and a gateway setting must not reach every other request of the process.
- `func withFiniteTimeout(hc *http.Client, atLeast time.Duration) *http.Client` — withFiniteTimeout returns a client that gives up on a dead connection of its own accord. The client is copied, never changed in place: proxyutil may hand back http.DefaultClient, and a deadline written into that one would reach every other part of the program. A deadline the caller already set is kept when it is shorter than the one asked for here.

## external/gateway/max/burst.go

### Types

- `type burstBuffer struct` — burstBuffer holds the messages of each chat until its burst is complete.
- `type burstEntry struct` — burstEntry is one open burst: what arrived so far and the clock that ends it.

### Functions

- `func newBurstBuffer(window time.Duration, flush func(context.Context, inbound, string)) *burstBuffer` — _no description in the code_
- `func (bb *burstBuffer) add(ctx context.Context, in inbound, key string)` — add takes one message of a chat into its burst and restarts the clock that ends it, so a person writing several messages is answered once.
- `func (bb *burstBuffer) fire(key string)` — fire delivers the completed burst of one chat.
- `func (bb *burstBuffer) flushKey(key string)` — flushKey delivers what a chat still holds, for a command that must not wait behind the burst it interrupts.
- `func (bb *burstBuffer) flushAll()` — flushAll delivers every held burst: what is held here is already past the cursor, so a stop that dropped it would lose the message for good.
- `func mergeInbound(a, b inbound) inbound` — mergeInbound folds the next message of a burst into the one before it: the texts follow each other and the pictures add up.

## external/gateway/max/chatwatch.go

### Types

- `type postedTexts struct` — postedTexts remembers what this bot delivered on its own, so the watcher does not post the same answer a second time. The window is ten minutes rather than the three seconds of dupGuard: the watcher reads the conversation on a two second beat and the turn that wrote the answer may already be over.
- `type turnMarks struct` — turnMarks remembers how far into a conversation this bot has already posted on its own. The transcript keeps a turn's assistant text as one message, so a turn that wrote four short lines sits there as a single block. Comparing texts does not catch that: the block is not equal to any line that was sent. Without the mark the watcher repeated the whole block as one long message right after the chat had received the same words one by one (20.11.2026, 895 characters at 15:34).

### Functions

- `func newPostedTexts() *postedTexts` — _no description in the code_
- `func postedKey(sessionID, text string) string` — _no description in the code_
- `func (p *postedTexts) mark(sessionID, text string)` — _no description in the code_
- `func (p *postedTexts) has(sessionID, text string) bool` — _no description in the code_
- `func newTurnMarks() *turnMarks` — _no description in the code_
- `func (t *turnMarks) remember(sessionID string, at int)` — _no description in the code_
- `func (t *turnMarks) endedAgo(sessionID string) time.Duration` — endedAgo reports how long ago a turn of this conversation recorded its end. It is negative when no turn of this bot has ever marked one.
- `func (t *turnMarks) floor(sessionID string) int` — _no description in the code_
- `func (b *Bot) markTurnEnd(sessionID string)` — markTurnEnd records that everything the conversation holds right now was delivered by this bot's own turn. Called where the turn ends (dispatch.go), so the watcher afterwards only sees what appeared later - the answer of a turn no chat started.
- `func (b *Bot) armWatchers(ctx context.Context)` — armWatchers starts a watcher for every conversation a chat holds. It runs once at Start, so a bot that restarts keeps watching the conversations people are bound to instead of waiting for them to write again.
- `func (b *Bot) armWatcher(ctx context.Context, sessionID string)` — armWatcher starts watching one conversation, once. The watcher lives as long as the bot unless nobody holds the conversation any more.
- `func (b *Bot) disarmWatcher(sessionID string)` — disarmWatcher stops watching a conversation nobody holds any more.
- `func (b *Bot) watchSession(ctx context.Context, sessionID string, seen int, settled bool)` — watchSession posts into the chats everything the conversation gains that this bot did not write.
- `func (b *Bot) anyOurs(keys []string) bool` — anyOurs reports whether one of the chats holding the conversation runs a turn this bot started.
- `func (b *Bot) postToChats(ctx context.Context, sessionID string, keys []string, text string)` — postToChats delivers one answer of a background turn into every chat that holds the conversation at this moment.
- `func targetOfKey(key string) (Target, bool)` — targetOfKey turns a chat key back into the address MAX understands. A private conversation is keyed by the person (sessionstore.SessionKey) and MAX writes to a person by user_id; a group is keyed by the chat and written by chat_id.

## external/gateway/max/client.go

**What this file is for.** Package max is the MAX messenger gateway: the bot's own HTTP client and the adapter that turns incoming messages into Coddy sessions. The client is written by hand rather than on the official library, and every rule below exists for a measured reason: an audit of max-bot-api-client-go/v2@v2.4.4 against a fake server reproduced each of the failures these rules avoid. - The HTTP status stays on the error. The official client drops it, so a 429 and a 500 with the same body are indistinguishable and a caller cannot tell a rate limit from a refusal. - A 429 is waited out, up to maxRetryAfter, and only a 429: MAX refuses the request before doing the work, so a repeated POST cannot post a second message. Nothing else is retried for a write, because a 5xx or a broken connection may well have been processed. - Response bodies are read through a limit. Without one, a hostile or misconfigured server makes the process allocate without bound: the audit read a 100 MiB body into a JSON string and the heap grew by ~484 MiB. - The update page is decoded in two steps. One malformed element must not drop the page: the official client fails the whole response on a single bad update, the cursor does not move, and the same page is re-fetched forever. - The cursor belongs to us and only a successful poll moves it. The official client answers a failed poll with marker 0, so the loop its own documentation shows loses the position and replays everything. - Polls are not paced here. The pause between them belongs to the caller: the official WithPollingPause is dead code, and against instant empty answers the client spins at roughly 2000 requests a second. - Writes are paced here, and only writes. The API refuses a bot that sends faster than two requests a second (the 429 of the schema), and the refusal costs a whole round trip to discover; a pacer in the transport holds every POST, PUT and DELETE at that rate whatever calls it, while a GET - the long poll above all - stays as fast as its caller asks.

### Types

- `type Client struct` — Client talks to MAX with one bot token.
- `type Option func(*Client)` — Option configures a Client.
- `type videoDetails struct` — videoDetails is the answer of GET /videos/{token}: the direct links of the file by resolution, and its duration.
- `type APIError struct` — APIError is a refusal from MAX, carrying the status the API answered.
- `type pacer struct` — pacer spaces a client's writes at writeGap apart - two a second, the rate MAX tolerates. It is a plain reservation rather than a token bucket: every waiter takes the next free instant and the call after it is pushed one gap further, so a burst of callers leaves in the order they arrived, whatever they do between the reservation and the request. Waiting for a slot honors the context, so a cancelled turn does not sit out the gap.

### Functions

- `func WithHTTPClient(hc *http.Client) Option { return func(c *Client) { c.http = hc } }` — WithHTTPClient sets the HTTP client. It is the one that carries the MinCifry root certificate, the proxy and the timeout, and its timeout must exceed the poll timeout: the official client ships 30 s for both, and a held poll then reads as a timeout after 93 s of retries.
- `func WithBaseURL(base string) Option` — WithBaseURL points the client at another API root, for tests.
- `func WithCursor(path string) Option { return func(c *Client) { c.cursorPath = path } }` — WithCursor keeps the poll marker in path, so a restart resumes where the bot stopped.
- `func WithPollTimeout(d time.Duration) Option { return func(c *Client) { c.poll = d } }` — WithPollTimeout sets how long the server may hold one poll open.
- `func NewClient(token string, opts ...Option) *Client` — NewClient returns a client for token. The token travels in the Authorization header as MAX wants it: the raw value, with no "Bearer " prefix.
- `func (c *Client) Cursor() int64` — Cursor is the marker of the last successful poll.
- `func (c *Client) loadCursor()` — _no description in the code_
- `func (c *Client) saveCursor(v int64) error` — saveCursor records a marker, in memory and on disk. A write to a temporary file plus a rename keeps a reader from ever seeing half a number.
- `func (c *Client) Updates(ctx context.Context) ([]Update, error)` — Updates makes one long poll: GET /updates. It returns the page and advances the cursor when the poll succeeded and the server sent a new non-zero marker. A page with a malformed element returns the updates that parsed together with ErrBadUpdate. It is the convenience of a caller with no handler to run between the page and the next poll; the poll loop uses fetchUpdates instead, so the cursor advances only after the page is handled.
- `func (c *Client) fetchUpdates(ctx context.Context) ([]Update, int64, error)` — fetchUpdates makes one long poll and returns the page beside the marker the server answered. It does not advance the cursor: the caller decides when the page is handled, so a stop in the middle of it replays the page on the next process instead of losing the unhandled rest.
- `func (c *Client) Me(ctx context.Context) (User, error)` — Me reads the bot's own card: GET /me. A revoked or mistyped token is refused here, which is what makes this the cheapest call to probe a token with.
- `func (c *Client) Send(ctx context.Context, out Outgoing) (string, error)` — Send posts an outgoing message and returns the id MAX gave it.
- `func (c *Client) SetCommands(ctx context.Context, cmds []BotCommand) error` — SetCommands replaces the hint list the messenger shows when a person types "/" in a dialog with the bot or in a group: PATCH /me/commands. The list travels in the order given, and an empty one takes the hints away instead of sending a null the API does not read as a list. It is a write, so it waits its turn in the client's pacer (two a second, the rate MAX tolerates) like every other non-GET request.
- `func (c *Client) SendAction(ctx context.Context, chatID int64, action string) error` — SendAction posts one chat action. Unlike the message routes the chat travels in the path, and the action is the whole body: the schema's ActionRequestBody has one required field and carries no message ids, so mark_seen reads the chat rather than a list of messages. It is a write, so it waits its turn in the client's pacer like every other non-GET request.
- `func imageAttachment(token string) map[string]any` — imageAttachment renders a stored photo in the shape the API takes it: an image attachment carrying the token UploadImage returned.
- `func fileAttachment(token string) map[string]any` — fileAttachment renders a stored document in the shape the API takes it: a file attachment carrying the token UploadFile returned.
- `func (c *Client) UploadImage(ctx context.Context, name string, data []byte) (string, error)` — UploadImage stores an image in MAX and returns the token an outgoing message carries as an image attachment.
- `func (c *Client) UploadFile(ctx context.Context, name, mime string, size int64, r io.Reader) (string, error)` — UploadFile stores a document in MAX and returns the token an outgoing message carries as a file attachment. size is how many bytes r must yield: the upload is a stream, so the request declares its length up front. A reader that yields less fails at the transport; one that yields more is cut at size, so a caller whose content may grow takes its size from the same read that verified the content.
- `func (c *Client) VideoFile(ctx context.Context, token string) (string, int, error)` — VideoFile asks the platform where the file of a video attachment is. The payload of a video carries a player page, not the file, so the bytes come from here: the best resolution the platform offers, or "" when it offers none (a video still being processed answers that way).
- `func (c *Client) uploadMedia(ctx context.Context, kind, name, mime string, size int64, r io.Reader) (string, error)` — uploadMedia stores media in MAX and returns the token an outgoing message carries as an attachment of that kind. The API takes media in two calls: POST /uploads?type=<kind> answers an address of its own, and the bytes go there as multipart/form-data in a field named "data", with no authorization at all; that answer names the stored media by a token - the first answer carries no token at all. Both calls are writes, so both are paced like writes. Neither is retried: a repeated upload leaves a second copy in the messenger's storage, and a copy nobody sends is nobody's to take away. The body is streamed, never held: a document may be tens of megabytes, and a buffer that size would be the whole process's problem instead of one file's. The multipart envelope around the stream is therefore built by hand, which keeps the request's length known - the API is given no chunked body.
- `func uploadEnvelope(name, mime string) (head, tail []byte, contentType string, err error)` — uploadEnvelope is the multipart form-data around the file itself: the part header before it and the closing boundary after it. Built by hand rather than by multipart.Writer so that the three pieces can be counted before the first byte leaves, and the request still carries a length.
- `func escapeFilename(name string) string` — escapeFilename keeps a name inside the part header it is written into: a quote ends the value early and a newline starts a header of its own.
- `func (c *Client) EditMessage(ctx context.Context, messageID, text string, buttons [][]Button) error` — EditMessage replaces the text of a message the bot sent and, when buttons is not nil, its inline keyboard: nil leaves the attachments as they are, an empty non-nil slice takes them away. PUT /messages reads an empty attachments list as "delete them" and a missing one as "leave them alone", which is exactly the distinction the two forms of buttons carry.
- `func (c *Client) EditText(ctx context.Context, messageID, text string) error` — EditText replaces the text of a message the bot sent, leaving its attachments as they are: PUT /messages.
- `func (c *Client) EditMarkdown(ctx context.Context, messageID, text string) error` — EditMarkdown replaces the text of a message and asks MAX to render it as markdown. The agent writes markdown, and the client draws bold, code and headings from it - the same shape the web shows, instead of the markers.
- `func attachments(buttons [][]Button) []any` — attachments renders an inline keyboard in the shape the API takes it (schema.yaml, InlineKeyboardAttachmentRequest): [{"type":"inline_keyboard","payload":{"buttons":[[{"type":"callback", "text":"Approve","payload":"ask:9f3c:0"}]]}}] An empty non-nil slice renders as an empty list, which is how an edit takes a keyboard away. Buttons without an explicit type are callback buttons, the only kind this bot posts.
- `func (c *Client) AnswerCallback(ctx context.Context, callbackID, notification string) error` — AnswerCallback answers a button press: POST /answers. The notification is what the presser sees.
- `func (e *APIError) Error() string` — _no description in the code_
- `func (e *APIError) TooManyRequests() bool { return e.Status == http.StatusTooManyRequests }` — TooManyRequests reports whether the refusal is a rate limit.
- `func IsStatus(err error, status int) bool` — IsStatus reports whether err is a MAX refusal with this HTTP status.
- `func IsTransient(err error) bool` — IsTransient reports whether err may well not happen again: the network, a server error or a rate limit, as opposed to a refusal that will stand (a bad token, a message that does not exist).
- `func (p *pacer) wait(ctx context.Context) error` — wait blocks until this client's next write may go out.
- `func (c *Client) do(ctx context.Context, method, path string, q url.Values, in, out any) error` — do sends one request and waits out a 429.
- `func (c *Client) once(ctx context.Context, method, path string, q url.Values, body []byte, out any) error` — once performs a single request.
- `func parseAPIError(resp *http.Response) error` — parseAPIError reads the error body ({"code","error","message"} per the API schema) and the pause a 429 asked for.

## external/gateway/max/commands.go

### Types

- `type contextHeader struct` — contextHeader names what a breakdown belongs to. The sizes alone say nothing about which model they are measured against or which conversation they describe, so /context carries the conversation's human name, the model id and the window that model runs with (0 when no window is known).

### Functions

- `func parseCommand(text string) (string, string)` — parseCommand splits "/word rest" into its command word and the rest.
- `func invisibleRune(r rune) bool` — invisibleRune reports the characters a reader cannot see and that must not decide whether a message is a command. MAX puts a zero-width no-break space behind a slash it quotes, so a quoted "/rpa-feat" comes back as "/\ufeffrpa-feat": the slash still leads and the word behind it is no command anybody knows, and the message was dropped whole.
- `func trimInvisible(s string) string` — trimInvisible cuts the invisible characters from both ends of s.
- `func dropInvisible(s string) string` — dropInvisible removes the invisible characters from anywhere in s: a quote of a line we sent carries the zero-width guards we put between the letters of a host name, and none of them means anything to a reader.
- `func knownCommand(cmd string) bool` — knownCommand reports whether cmd is a built-in command or a settings command the bot hands to the session. Anything else that starts with a slash is somebody else's command and is ignored.
- `func changesSettings(cmd string) bool` — changesSettings reports whether cmd changes the session's settings or replaces the conversation.
- `func adminEverywhere(cmd string) bool` — adminEverywhere reports the settings that belong to the admins in every chat, not only where the conversation is shared. Moving a chat to another model and throwing a conversation away are not the same as picking a mode for a turn: the first decides what every later turn costs, the second destroys history. A group has always been guarded; a personal chat is where the plain user lives, and the model menu there was the one door left open (29.10.2026).
- `func isSettingsCommand(cmd string) bool` — _no description in the code_
- `func (b *Bot) helpText() string` — _no description in the code_
- `func (b *Bot) handleModelCommand(ctx context.Context, in inbound, key string)` — handleModelCommand opens the model menu when no id is given. A direct "/model <id>" is handled by the session turn and changes the model in text.
- `func modelMenuText(current string) string` — modelMenuText is the text above the model keyboard.
- `func buildModelKeyboard(models []config.ModelEntry, current string) [][]Button` — buildModelKeyboard returns one button per configured model, with a tick on the current one. Every payload carries the model action prefix so the tap is recognised in HandleCallback.
- `func callbackValue(prefixLen int, value string) string` — callbackValue returns the payload a button carries for value, next to a prefix of prefixLen bytes. A value that fits travels as itself; a longer one travels as a digest, because truncating it would send back a name nothing is stored under - the tap would be rejected and the keyboard would look broken.
- `func modelCallbackValue(model string) string` — modelCallbackValue returns the payload carried by one model button.
- `func resolveModelCallback(models []config.ModelEntry, payload string) (string, bool)` — resolveModelCallback maps a payload back to a configured model id. A model dropped from the configuration since the keyboard was sent resolves to nothing, which is better than applying a name that is gone.
- `func (b *Bot) handleContextCommand(ctx context.Context, in inbound, key string)` — handleContextCommand reports the session's context breakdown.
- `func (b *Bot) contextHeader(st *session.State) contextHeader` — contextHeader builds the header for st. The model and the window come from the same resolution every other reader uses, so /context cannot disagree with the composer or with usage_update.
- `func (b *Bot) handleModelCallback(ctx context.Context, c *Client, u Update, cb Callback, st *session.State) (string, bool, error)` — handleModelCallback applies a model chosen from the inline keyboard and edits the menu message so the tick moves to the new model. It returns the notification to show the presser and whether the menu was edited.
- `func sameModelKeyboard(u Update, models []config.ModelEntry, newModel string) bool` — sameModelKeyboard reports whether the message the callback came from already shows the keyboard for newModel. It reads the inline keyboard from the message body carried by the callback update, if any.
- `func sameButtonKeyboard(attachments []json.RawMessage, want [][]Button) bool` — sameButtonKeyboard reports whether the attachments already show the wanted keyboard, row by row and button by button.
- `func formatContextBreakdown(bd *session.ContextBreakdown, head contextHeader) string` — formatContextBreakdown renders a session's context breakdown for /context: what the numbers belong to (conversation, model, its window), the sizes themselves, and how much of the window the estimate takes. It is plain text on purpose: MAX does not render markdown, so a "**bold**" or a fenced block would reach the chat as literal asterisks and backticks. The sizes are one per line without column padding for the same reason - a proportional font in the chat would not line them up anyway.
- `func groupDigits(n int) string` — groupDigits writes an integer with a space every three digits, so a count of 183289 reads as 183 289 in a chat.

## external/gateway/max/commands_menu.go

### Types

- `type BotCommand struct` — BotCommand is one row of the hint list: the word typed after "/" and the one-line description shown beside it.

### Functions

- `func botCommands() []BotCommand` — _no description in the code_
- `func (b *Bot) publishCommands(ctx context.Context)` — publishCommands replaces the messenger's hint list with botCommands. It is best effort on purpose: a bot that cannot publish its hints still answers people, so the failure is logged and never returned. A stopped bot has no client to publish through, and nothing to publish for.

## external/gateway/max/dedupe.go

### Types

- `type dupGuard struct` — dupGuard remembers what this bot has just posted, so a second path cannot post the same line into the same chat again. The window is time-based on purpose: the two paths run in different goroutines and share no identifier.

### Functions

- `func newDupGuard() *dupGuard` — _no description in the code_
- `func (g *dupGuard) repeat(target Target, text string) bool` — repeat answers whether this exact text already went to this exact target inside the window, remembering it when it did not.
- `func (g *dupGuard) repeatCall(target Target, callID string) bool` — repeatCall answers whether the card of this very call already reached this chat. Two roads of one turn post the same call and share its id, so the id is what tells a copy from a genuine second call. The text does not: every card of a tool bears the tool's name at the moment it is posted, and three commands of one request went out 12 ms apart on 02.12.2026 - guarded by text, two of them were dropped as copies and the count of repeats never appeared.

## external/gateway/max/delivery.go

### Functions

- `func (b *Bot) sendText(ctx context.Context, c *Client, target Target, text string) error` — sendText posts one message, repeating what may well not happen again. A refusal that will stand - a bad token, a chat that no longer exists, a message MAX will not take in any shape - comes back at once: repeating it would only make the person wait twice for the same refusal.
- `func (b *Bot) park(target Target, text string)` — park keeps an answer MAX never took, so the next connection can send it.
- `func (b *Bot) flushOutbox(ctx context.Context)` — flushOutbox sends what earlier attempts could not deliver. It runs once the bot has a client, which is the only moment a parked answer has a way out.
- `func (b *Bot) SetOutboxPath(path string) *Bot` — SetOutboxPath keeps undelivered answers in path, so that a network blip costs a delay instead of the answer. An empty path keeps them in memory only.

## external/gateway/max/dispatch.go

### Types

- `type inbound struct` — inbound is a message the bot will answer.
- `type seenIDs struct` — _no description in the code_

### Functions

- `func (b *Bot) Handle(ctx context.Context, u Update) error` — Handle routes one update. It satisfies the Handler the poll loop hands updates to: a callback is answered, a created message becomes a session turn, everything else - an edit, a reaction - is ignored. The bot never answers itself: its own messages arrive back as updates, and are told apart by the is_bot flag of their sender.
- `func (b *Bot) handleMessage(ctx context.Context, u Update) error` — handleMessage turns one created message into an enqueued turn, or ignores it.
- `func (b *Bot) deliver(ctx context.Context, in inbound, key string)` — deliver hands one message, or the burst that completed it, to the worker of its session, and tells the person when the queue is full.
- `func (b *Bot) allowed(chatID, userID int64, isGroup bool) bool` — allowed applies the access level and the admin-only isolation of the chat.
- `func (b *Bot) markSeen(ctx context.Context, chatID int64)` — markSeen tells MAX the chat has been read, and the person's own message turns from one tick into two - the only "your message reached me" the platform shows without a line of its own in the chat. Best effort: a chat left unread is a worse chat, never a failed turn.
- `func (b *Bot) typingKeepAlive(ctx context.Context, chatID int64) (stop func())` — typingKeepAlive renews the "typing…" hint until the returned stop is called or the turn's context ends: MAX shows the action for a few seconds and a turn lasts minutes. The first action goes out at once, so the chat answers the person's message before the first word of the answer exists.
- `func (b *Bot) sendAction(ctx context.Context, c *Client, chatID int64, action string)` — sendAction posts one chat action, best effort and bounded: a refused hint is a line in the log, and nobody loses an answer over it.
- `func (b *Bot) enqueue(ctx context.Context, in inbound, key string) (accepted, queued bool)` — enqueue hands a message to the worker of its session key, so one session runs one turn at a time. It reports false when the bot is stopping: the message then stays in the stream for the next process. A queued message counts as in flight from here.
- `func (b *Bot) sessionWorker(ctx context.Context, ch chan workerJob)` — _no description in the code_
- `func (b *Bot) processMessage(ctx context.Context, in inbound, key string)` — processMessage runs the turn of one message in the worker of its session key.
- `func (b *Bot) waitNote(sessionID string) string` — waitNote is the promise a chat gets while its message waits for somebody else's turn: the message is kept, and it runs by itself once the session is free. A session standing on a question is not working, and saying "work is going on" there would hide the only thing the person has to do.
- `func (b *Bot) runTurn(ctx context.Context, params acp.SessionPromptParams, sender acp.UpdateSender, opts *session.PromptRunOpts, onBusy func()) (*acp.SessionPromptResult, error)` — runTurn runs one turn, waiting out a session whose previous turn has not finished yet.
- `func (b *Bot) answerTarget(in inbound) Target` — answerTarget is where the answer to in goes.
- `func (b *Bot) reply(ctx context.Context, in inbound, text string)` — reply posts a short service message into the chat the message came from.
- `func (b *Bot) turnDir(ctx context.Context, chatID int64, isGroup bool) (dir string, promised bool, err error)` — turnDir is the directory a turn works in, and whether the chat actually promises it. A group's workspace is promised by the admin who set it, so a conversation living elsewhere has to give way to it. The gateway's own directory is promised by nobody: it is only where a new conversation starts, while a conversation that already exists keeps the directory it was created in - which is exactly what /resume relies on. On 25.11.2026 the default was enforced like a promise, so every switch to a conversation in another directory was replaced by an empty one about twenty seconds later, and /context then truthfully reported nothing to show.
- `func (b *Bot) ensureSession(ctx context.Context, key, dir string, promised bool) (*session.State, error)` — ensureSession gets or creates the session for key in dir. A conversation this gateway starts is stamped with where it came from. A session keeps the directory it was created in, so a chat that ends up in another directory gets a session of its own: the old one stays on disk and stays readable in the web interface, and nothing is thrown away to change a path. That replacement happens only when the chat promises the directory (promised): a chat that merely has a default one keeps whatever conversation it was given, so /resume is never undone by our own bookkeeping.
- `func (b *Bot) applyInitialModel(ctx context.Context, st *session.State)` — applyInitialModel stamps the gateway's own model on a session that is just beginning: the model last picked on this surface, or the alphabetically first configured one. A session that already chose keeps its model.
- `func rawUpdate(u Update) string` — rawUpdate is the update as it came off the wire, cut to a readable length. The bytes kept at parse time are preferred: marshalling our own struct back would hide a field the struct does not name.
- `func newSeenIDs(limit int) *seenIDs` — _no description in the code_
- `func (s *seenIDs) add(id string) bool` — add records id and reports whether it was new.
- `func surfaceSystemPrompt() string { return maxGuidance }` — surfaceSystemPrompt is what the gateway hands the session for one turn.

## external/gateway/max/documents.go

### Types

- `type fileSession interface` — fileSession is the chat's own session as the document guard needs it: the id and the bundle it keeps artefacts in, the working directory its sources are confined to, and the restriction this turn runs under.

### Functions

- `func outgoingKind(name string) string` — outgoingKind says how a file is sent: "" when this gateway does not send that kind at all, else "video", "audio" or "file" - the three attachment types MAX keeps apart.
- `func fileLimit(kind string) int64` — fileLimit is the largest file of this kind that may go out: the platform's own limits for video and sound, our measured one for documents.
- `func (s *Sender) sendFiles(sessionID string, files []session.ToolFile)` — sendFiles posts the documents a finished call of the chat's own session left for it, one message each, captioned with the name and what the client wrote. Only artefacts of this chat's session are sent: a subagent's call belongs to another session and is not the chat's to see, and an id the session does not hold resolves to nothing. A document the messenger refuses is left out and the answer still comes.
- `func (s *Sender) freshFiles(files []session.ToolFile) []session.ToolFile` — freshFiles drops the artefacts this turn has already delivered. The core reports a finished call more than once, and every report used to send the file again: on 13.12.2026 at 09:00 the same 4 595-byte document reached the chat twice, two seconds apart. An artefact without an id cannot be compared and goes through as it is.
- `func (s *Sender) postDocument(sessionDir string, file session.ToolFile)` — postDocument resolves one artefact and sends it, logging what it cost. Every failure is one document's own: the turn goes on.
- `func (s *Sender) sendFileMessage(ctx context.Context, out Outgoing, pauses []time.Duration) (string, int, error)` — sendFileMessage posts a message carrying a document and retries only the message: attachment.not.ready says the upload is still being processed and answers a later attempt, while a repeated upload would leave a second copy.
- `func documentCaption(name, written string) string` — documentCaption is the name first and what the client wrote after it, cut at the message budget with an ellipsis so the API never refuses the length. The budget is counted the way the answer splitting counts it (splitText): in the units MAX itself uses, on the text as it leaves the machine. A rune count let 4000 emoji arrive as 8000 units, the platform then refused the message carrying the file, and the refusal was silent (cross-review 06.12.2026).
- `func documentName(file session.ToolFile, artifact session.Artifact, path string) string` — documentName is what the chat calls the file: the name the client gave, the name the store recorded, or the last resort of the snapshot's own name.
- `func verifySnapshot(handle *os.File, want string) error` — verifySnapshot reads the copy once and puts it back at its start: the digest the manifest recorded is what the session captured, and a copy that differs is refused rather than sent. The gap between this read and the upload is safe because the store writes its copies read-only (0444, a tamper has to chmod first) and nothing in this process writes them.
- `func (s *Sender) confinedRefusal(artifact session.Artifact) string` — confinedRefusal is why a confined turn may not send this artefact, or "": the source it was captured from has to sit inside the session's working directory and outside the agent's home, the same rule a read obeys.
- `func fileRefusal(name, kind string, size int64) string` — fileRefusal is why a file is not sent, or "" when it is: the size the platform keeps to for that kind, and the kinds this gateway sends at all. Both checks run before the upload, because an upload that is then refused leaves a copy in the messenger's storage that nothing can delete. fileRefusal says why a file cannot go out; an empty answer means it may.
- `func kindWord(kind string) string` — kindWord names an attachment kind in Russian, for a sentence to the person.
- `func (s *Sender) tellFileLost(name string)` — refuseFile says in the chat why a file did not arrive, naming what it was. The turn goes on: one file's refusal is not the answer's failure. tellFileLost says in the chat that a document did not go. A file the person waited for and did not get is a refusal, and a refusal nobody hears is what the gateway promises never to do. One line per file, and it is sent to a card-less group too: a card hides the command, not the loss (cross-review 06.12.2026).
- `func (s *Sender) refuseFile(name, kind, reason string)` — _no description in the code_
- `func cleanDocumentName(name, fallback string) string` — cleanDocumentName is a name a chat can show: the base of whatever came in, with control characters dropped and the length bounded.
- `func clipRunes(s string, n int) string` — clipRunes keeps at most n runes of s, marking the cut.

## external/gateway/max/groups.go

### Types

- `type groupGate struct` — groupGate is what this build answers about a group chat: may the bot take part at all, and is the configuration complete enough to try. A build without group support carries the same type with the opposite answers (groups_stub.go), so the rest of the adapter never asks which build it is in: there is one call in one place.

### Functions

- `func newGroupGate(cfg *config.MaxGatewayConfig, log *slog.Logger) *groupGate` — _no description in the code_
- `func (g *groupGate) Enabled() bool { return true }` — Enabled reports whether this build carries group support at all.
- `func (g *groupGate) Note() string { return "Группы: включены в этой сборке." }` — Note is the line /help shows about groups.
- `func (g *groupGate) ConfigProblems() []string` — ConfigProblems lists the group entries this build cannot work with. A group entry is a chat with a negative id or with a workspace, and such an entry needs both the path and the access level written out: guessing either is how a bot ends up in a chat nobody meant to open. A problem does not stop the gateway. One mistyped group must not take the personal chats of its owner down, and an error returned from Start would have Coddy restart the whole adapter every five seconds. The entries are named once at startup, in the log and in a letter to the admins, and only those groups stay unanswered.
- `func (g *groupGate) Admit(chatID int64) error` — Admit says whether the bot may take part in this group. A group that is absent from the configuration, or present without a path or without an access level, is a group the bot does not answer in - the same as a group nobody allowed.
- `func (g *groupGate) reportOnce(chatID int64) bool` — reportOnce says whether this chat's refusal has not been logged yet: a group the bot was dragged into says one line, not one per message. A bot's log is read by a person, and a warning repeated on every message stops being read.
- `func groupTitle(u Update) string` — groupTitle takes the chat title out of the update when the platform sends one. The shape is not documented for these update types, so the probe reads the two places a title can sit and never fails: the admins are told the title is missing rather than being told nothing.
- `func personName(u User) string` — personName names the person an update came from, so a notification reads as something a human wrote rather than as an id.
- `func nonEmpty(parts ...string) []string` — _no description in the code_
- `func (b *Bot) handleGroupEvent(ctx context.Context, u Update, kind string) error` — handleGroupEvent turns a group membership change into a log line and, when it concerns the admins, into a message to each of them. Nothing is said in the group itself: the bot either works there or stays silent.
- `func groupAddedNote(chatID int64, title, who string, allowed bool) string` — _no description in the code_
- `func groupRemovedNote(chatID int64, title, who string) string` — _no description in the code_
- `func whoOrReason(who string) string` — whoOrReason answers with the name of the person, or with the reason there is none.
- `func placeName(title string, chatID int64) string` — placeName is the chat as an admin can recognise it: the title when the platform gave one, and the id always, because the id is what goes in the configuration.
- `func (g *groupGate) Workspace(chatID int64) (dir, notice string, err error)` — Workspace is the directory a group works in: the configured path, resolved to its real self. Resolving is not a formality - a path that is a symlink would otherwise confine the turn in name only, and the check would compare the name of a place with the place itself. A path that is gone, unreadable or not a directory refuses the turn and, at most once an hour per chat, produces a notice for the admins. The notice is returned rather than sent: the gate has no client, and one thing that talks to MAX is enough.
- `func resolveWorkspace(path string) (string, error)` — resolveWorkspace follows every symlink and checks that what is left is a directory the bot can open.
- `func (g *groupGate) workspaceNotice(chatID int64, path string, cause error) string` — workspaceNotice builds the message to the admins, or returns an empty string when one already went out within the hour.

## external/gateway/max/groups_stub.go

### Types

- `type groupGate struct` — groupGate is the group policy of a build without group support: it refuses every group, and it refuses to start when the configuration expects groups to work. The type mirrors groups.go, so the rest of the adapter has one call in one place and never asks which build it is in.

### Functions

- `func newGroupGate(cfg *config.MaxGatewayConfig, log *slog.Logger) *groupGate` — _no description in the code_
- `func (g *groupGate) Enabled() bool { return false }` — Enabled reports whether this build carries group support at all.
- `func (g *groupGate) Note() string` — Note is the line /help shows about groups.
- `func (g *groupGate) ConfigProblems() []string` — ConfigProblems names the entries this build cannot honour. Silently ignoring them would leave a person believing the bot works in a group it cannot even see; stopping the gateway over them would take the personal chats down, so the entries are reported once at startup and stay unanswered.
- `func (g *groupGate) Workspace(int64) (string, string, error) { return "", "", errGroupsNotBuilt }` — Workspace refuses too: a build without group support has no group directory, because it has no group.
- `func (g *groupGate) Admit(int64) error { return errGroupsNotBuilt }` — Admit refuses every group, listed or not.
- `func (g *groupGate) reportOnce(chatID int64) bool` — reportOnce says whether this chat's refusal has not been logged yet.
- `func (b *Bot) handleGroupEvent(_ context.Context, u Update, kind string) error` — handleGroupEvent records a membership change and does nothing else: a build without group support has no admission rules to announce, and telling the admins about a chat the bot cannot work in would be noise.

## external/gateway/max/history.go

### Types

- `type transcriptReader func(sessionID string) (msgs []llm.Message, known bool)` — transcriptReader hands the bot the messages of a session it did not author, and says whether it knows that session at all. The second answer is not decoration: a conversation Coddy has not loaded yet returns no messages, and that is indistinguishable from an empty one unless the reader says which it is. The gateway adapter never opens the session store itself: the process wires this at startup, so a bot built in a test has no reader and posts no card.

### Functions

- `func (b *Bot) SetTranscript(read transcriptReader)` — SetTranscript hands the bot the reader it asks for a session's messages. A nil reader, or one that knows nothing about a session, leaves /resume as it was: the confirmation alone.
- `func historyCard(title string, msgs []llm.Message) string` — historyCard is the message that opens a switched conversation: the divider, then one line per message of the tail. The card is a single message, and MAX refuses a text longer than maxTextRunes, so the oldest lines give way rather than the whole card: a note counts what stayed behind and names the button that holds the transcript in full.
- `func historyNote(dropped int) string` — historyNote counts the lines that did not fit the card, so a short card reads as a budget rather than as a conversation that had little in it.
- `func historyName(title string) string` — historyName is the title the card shows: a session without one is called by what it is rather than by an empty pair of quotes.
- `func historyCount(n int) string` — historyCount is the Russian count of messages: 1 сообщение, 2 сообщения, 5 сообщений.
- `func historyLines(msgs []llm.Message, limit int) []string` — historyLines renders the tail of a transcript, newest first, one line each: the operator reads a card from the end of the conversation back. A tool step and a system message say nothing a person would recognise, so they are skipped; an assistant answer that is empty (a call without text) is skipped with them.
- `func historyLine(m llm.Message, limit int) string` — historyLine is one message as a single line: when it was said, who said it and what was said, shortened to limit runes.
- `func plainText(text string) string` — historyStamp renders when a message was appended, in the shape the operator asked for: DD.MM.YY-hh:mm:ss, in the machine's own zone so it matches the clock on the wall rather than UTC. A message stored before the field existed has no time, and its line simply starts with the speaker. plainText is a message as a messenger shows it. MAX renders neither headings nor code spans, so their markers reached the reader as characters: a card carried "## Объём" and `L_POOLS` verbatim (25.11.2026). The markers go, the words stay; single underscores are left alone, because L_POOLS is a name and not an italic phrase.
- `func historyStamp(createdAt string) string` — _no description in the code_
- `func historyTranscript(msgs []llm.Message) string` — historyTranscript is the whole conversation, for the button: every message with its speaker, in full, so a page can be read like the chat it came from. Newest first, exactly like the card it opens from. The card reads from the end of the conversation back, and opening it used to turn the conversation round: the same messages arrived oldest first, so the last thing said appeared below everything else and the reader had to scroll to the end of a long page to find out where they were. The order is the card's order; the button only shows more of it.
- `func (b *Bot) postHistoryCard(ctx context.Context, c *Client, in inbound, id, title string)` — postHistoryCard puts the card of the conversation the chat was just switched to into that chat. It says nothing when no reader is wired: a switch then reads as it did before.
- `func textUnits(text string) int` — textUnits is the length MAX itself measures: a text is refused when its UTF-16 code units pass the platform limit, not when its characters do. Every emoji a line carries (🤖 for the agent, 👤 for the person) lies outside the basic plane and costs two units, so thirty lines measured in runes fit while the same thirty lines measured in units do not - and the card, promised to the reader, was refused as too long.
- `func clipUnits(text string, budget int) string` — clipUnits cuts text until it fits the budget in the units the platform counts, marking the cut so a reader knows there was more.
- `func shortenRunes(text string, limit int) string` — shortenRunes cuts text to limit runes, marking the cut so a reader knows there was more.

## external/gateway/max/identity.go

### Functions

- `func (b *Bot) identityNote(in inbound) string` — identityNote is what the agent learns about the person whose message started this turn. Until 19.11.2026 it learned nothing. The platform's user id came in with the update, the access rules rested on it - admins, user groups, the access level of the chat - and the model itself never saw it, so it could not tell the bot's admin from a stranger who found the bot. The second instance of Coddy (Marlen, on the d-coddy box) disclosed a family's names and dates in MAX for exactly that reason: it had no way to know who was asking and could not check. The note rides in the surface system prompt rather than in the message text, so the person's own words stay exactly as written and the agent reads the identity as a fact about the chat instead of something the sender claims.

## external/gateway/max/incoming.go

### Types

- `type savedFile struct` — savedFile is one attachment that reached the disk.

### Functions

- `func inboxFolder(kind string) string` — inboxFolder is the folder an attachment of this kind goes to: a document is read, while a picture, a recording and a video are looked at or listened to.
- `func inboxPath(cwd, kind string) string` — inboxPath is the folder of one kind inside a conversation's working directory.
- `func (b *Bot) receiveFiles(ctx context.Context, cwd string, files []InboundFile) ([]savedFile, []string)` — receiveFiles fetches every attachment that is not a picture into the conversation's folder. Pictures arrive already downloaded (the model reads them), so they are saved by saveIncoming instead. Every failure comes back as a sentence for the chat: a person who sent a file has to learn that the bot does not have it.
- `func (b *Bot) receiveFile(ctx context.Context, cwd string, f InboundFile, index int) (savedFile, error)` — receiveFile downloads one attachment to its folder.
- `func (b *Bot) saveIncoming(cwd string, kind, name string, data []byte) (savedFile, error)` — saveIncoming writes a picture the turn already downloaded. The bytes are the ones the model gets, so a picture is not fetched twice.
- `func (b *Bot) videoLink(ctx context.Context, token string) (string, int, error)` — videoLink asks the platform for the file of a video attachment.
- `func inboxLimit(kind string) int64` — inboxLimit is the largest file of this kind the platform itself accepts.
- `func (b *Bot) downloadIncoming(ctx context.Context, rawURL, path string, limit int64) (int64, error)` — downloadIncoming streams one file to path, never holding it in memory: a video of the largest size is not something to load into the bot.
- `func safeInboxName(name, ext string) string` — safeInboxName is the name a saved file gets: the one it arrived with when it is usable on this machine, else the same name repaired. A name is a name, not a path - separators, traversal and the characters Windows refuses never survive - and a name the system keeps for a device is pushed aside.
- `func freeInboxPath(dir, name string) string` — freeInboxPath is name in dir, numbered when that name is taken: an arriving file never replaces the one before it.
- `func inboxExt(path string) string` — inboxExt is the extension of a downloaded file, sniffed from its own bytes: a video arrives without a name, and a name without an extension is a file no tool will open by itself.
- `func inboxExtFor(head []byte) string` — inboxExtFor is the extension of a media type: the picture table first, since MAX sends pictures without a name, then what the system knows of the type.
- `func inboundDuration(kind string, size int64, raws ...int64) int64` — inboundDuration brings a length the platform reports into seconds, or 0 when no reading of the number can be trusted. The units are not consistent: the attachment's field came in milliseconds (a 4-second clip as 4000) and the video-details answer in microseconds (an 11.5-second clip as 11000000, which read as three hours at 2.4 MB). So the number is tried as milliseconds, as microseconds and as seconds, and the first reading that agrees with the file's own size wins; a number no reading fits is dropped rather than printed as a length nobody can believe.
- `func plausibleLength(kind string, size, seconds int64) bool` — plausibleLength says whether a length fits a file of this size for this kind: bytes per second have to stay inside the window of a real recording.
- `func inboxDisplayName(f InboundFile) string` — inboxDisplayName is how a file is named in a sentence to the person.
- `func incomingBlock(saved []savedFile) string` — incomingBlock is what the agent is told about the files a person sent: where each one lies, how big it is and how long it lasts. The gateway does not open them - a recording is not something a text model reads - so the note ends with what to do about it.
- `func inboxKindLabel(kind string) string` — inboxKindLabel names an attachment kind in Russian, for a sentence to the person and for the note to the agent.
- `func durationText(seconds int64) string` — durationText writes a length in seconds the way a person reads it.
- `func humanBytes(n int64) string` — humanBytes writes a size the way a person reads it: 12,3 МБ rather than 12918456 bytes.

## external/gateway/max/lateanswer.go

### Functions

- `func (b *Bot) watchSwitch(ctx context.Context, in inbound, key, sessionID string) string` — watchSwitch answers the note a chat gets when the switch landed on a conversation that runs a turn this bot did not start, and makes sure that conversation is watched. It reports an empty string when there is nothing to promise: our own turn delivers itself and a finished conversation has nothing to wait for.

## external/gateway/max/media.go

### Types

- `type receivedImage struct` — receivedImage is one picture of an incoming message: the part the model reads and the bytes themselves, which are saved to the conversation's media folder without a second download.
- `type addressless struct{ err error }` — addressless is an error that says what went wrong without saying where. An upload's address is its own authorization and a video's path carries the media token, so neither may reach the journal; the original stays wrapped, because the retry rules ask whether a failure was transient (cross-review 06.12.2026).

### Functions

- `func multimodalNote(model string) string` — multimodalNote answers a picture sent to a session whose model does not read images.
- `func (b *Bot) inboundImages(m Message) ([]ImageAttachment, error)` — inboundImages lists the image attachments of a message. A malformed attachment is reported through ErrBadUpdate so the caller can log it and carry on with the attachments that parsed.
- `func (b *Bot) downloadImages(ctx context.Context, images []ImageAttachment) ([]receivedImage, string, error)` — downloadImages fetches every image URL with the bot's own HTTP client, so the configured proxy and root certificates apply, and returns them as the session takes attachments. The first failure stops it and names the image.
- `func (b *Bot) downloadImage(ctx context.Context, imageURL string) ([]byte, error)` — downloadImage fetches one image URL and returns its bytes. The download is bounded by size and timeout, and no authentication header is sent: MAX image URLs carry their own token in the query string.
- `func fileType(declared string, data []byte) string` — fileType is the media type a downloaded file goes to the session with: a picture whatever the server declared, since a picture sent as a file is still one for the model; else the declared type, when it is one; else what the bytes look like.
- `func withoutAddress(err error) string` — withoutAddress is the text of a request's error without the URL it went to, which may carry a token.
- `func (a addressless) Error() string { return withoutAddress(a.err) }` — _no description in the code_
- `func (a addressless) Unwrap() error { return a.err }` — _no description in the code_
- `func hideAddress(err error) error` — hideAddress wraps err so its message carries no URL. Nothing to hide, nothing wrapped.
- `func safePath(path string) string` — safePath is a request path fit for a journal line: the video call names the media in its path, and a media token is as good as the file itself.

## external/gateway/max/mirror.go

### Types

- `type mirroredTurn struct` — mirroredTurn fans a turn out to the chat that belongs to it and to the surface that started it. A question or a permission prompt is asked on both: the person may be reading the page or the chat, and a turn that waits for an answer nobody can give stalls where it stands.

### Functions

- `func isSilentJobReport(text string) bool` — isSilentJobReport tells a job's quiet answer from a report with content.
- `func jobHeader(description string, at time.Time) string` — jobHeader marks a message a scheduled job sends into the conversation: the person must see at once that this is not a reply in the dialogue, but a task that fired on its own, and which one it was.
- `func (b *Bot) reportSession() (string, bool)` — reportSession is the conversation a scheduled job reports into: the chat of an administrator of this gateway, read from the binding that chat already holds. Nothing is minted here - a gateway whose administrator has never written has nowhere to report, and the report then stays in the job's own session.
- `func reportKey(admin int64) string` — reportKey is the binding key of an administrator's private chat: the same one a message typed there is filed under, so a report follows the conversation rather than a number kept beside the job.
- `func (b *Bot) SayJobReport(description string, at time.Time, text string) bool` — SayJobReport shows a scheduled job's report in the conversation of an administrator, headed as the job's own message rather than as a line of the dialogue it lands in. It refuses to invent a conversation: a gateway whose administrator has never written reports that it has nowhere to report, and the caller keeps the text in the job's own session instead of dropping it.
- `func (b *Bot) MirrorTurn(sessionID string, primary acp.UpdateSender) (acp.UpdateSender, func())` — MirrorTurn publishes a turn this bot did not start into the chat its session is bound to, and hands the turn back untouched when the chat owns it already: a message typed in MAX is answered there by the turn itself.
- `func (b *Bot) rememberChatID(key string, chatID int64)` — rememberChatID records the MAX chat id a store key is written in, learned from an inbound message.
- `func (b *Bot) chatIDOf(key string) int64` — chatIDOf answers the chat id last seen for a store key, zero when this bot has not seen that chat write since it started.
- `func (b *Bot) mirroredTyping(sessionID string) func()` — mirroredTyping shows the "typing…" hint in the chat while a turn started elsewhere runs, and stops it when the turn is over. The hint travels to a chat id, and a private conversation's key carries the person instead: the id comes from the last message that chat sent, which is why a conversation nobody has written in since the start shows no hint rather than guessing one.
- `func (b *Bot) Say(sessionID, text string)` — Say shows in the bound chat a line written on another surface, so a conversation opened in the browser reads in MAX as it does there.
- `func (b *Bot) chatSender(sessionID string) (*Sender, func())` — chatSender builds the sender of the chat the session is bound to, with nil when this bot serves no such chat or is not connected right now.
- `func (b *Bot) boundChat(sessionID string) (Target, bool)` — boundChat is the chat a session is bound to, read from the map of the chats this bot serves: a direct chat is keyed by its person, a group by its chat.
- `func (m *mirroredTurn) SendSessionUpdate(sessionID string, update interface{}) error` — _no description in the code_
- `func (m *mirroredTurn) RequestPermission(ctx context.Context, params acp.PermissionRequestParams) (*acp.PermissionResult, error)` — _no description in the code_
- `func (m *mirroredTurn) RequestQuestion(ctx context.Context, params acp.QuestionRequestParams) (*acp.QuestionResult, error)` — _no description in the code_
- `func firstAnswer[T any](ctx context.Context, real func(T) bool, asks ...func(context.Context) (T, error)) (T, error)` — firstAnswer runs the same prompt on every surface that can show it and keeps the first answer somebody gave. The prompts the answer did not come from are withdrawn through the cause of the shared context.

## external/gateway/max/model.go

### Types

- `type Update struct` — Update is one event from GET /updates. The message and callback bodies stay raw on purpose: the adapter parses what it needs when it needs it, so an odd field inside a body cannot fail the whole page (see client.go), and a poll pays only for the fields it reads.
- `type Message struct` — Message is the part of a MAX message the bot reads.
- `type MessageLink struct` — MessageLink ties a message to another one. The platform sends Type "reply" for a message written as an answer, and the quoted message inside.
- `type QuotedMessage struct` — QuotedMessage is what sits inside the link: the message the person answered. MAX gives its text directly, and not under a body - a detail worth naming, because a reader who looks for body.text finds nothing and concludes that the platform sent no text at all. That mistake was made on 01.12.2026, and the quotation was declared missing when it had been in hand all along. Attachments are the files of the answered message, and they arrive the same way the text does: inside the reply. Until 05.12.2026 this structure named none of them, so an answer to a picture reached the agent as an empty quotation - the person saw the picture in their own client, the agent saw nothing and had to guess (quotefiles.go).
- `type Text struct` — Text is a message's text body and any attachments it carries.
- `type Attachment struct` — Attachment is one entry in message.body.attachments. The payload stays raw so an odd attachment cannot fail the whole message body. Name, size, duration and transcription sit beside the payload, not inside it: MAX puts them at the attachment level.
- `type InboundFile struct` — InboundFile is one attachment of an incoming message, ready to be saved: what it is, where to fetch it and how it was called. The gateway saves whatever a person sends - picture, document, sound or video - so the agent works with the file itself instead of being told about it.
- `type ImageAttachment struct` — ImageAttachment is the payload of an attachment whose type is "image".
- `type Recipient struct` — Recipient names where a message arrived. MAX fills the update's own ChatID and UserID for some update types only: for the rest the address is here.
- `type Callback struct` — Callback is a button press.
- `type User struct` — User is the part of a MAX user card the bot reads.
- `type Target struct` — Target addresses one place: a person's chat with the bot, or a chat. MAX takes exactly one of the two.
- `type Button struct` — Button is one key of an inline keyboard. A press of it comes back as a message_callback update carrying Payload verbatim and the CallbackID that answers it. Type is always "callback" - the one kind a bot's own keyboard uses here - and attachments() fills it in when it is left empty.
- `type Outgoing struct` — Outgoing is what the bot posts.

### Functions

- `func (u *Update) UnmarshalJSON(data []byte) error` — UnmarshalJSON keeps the original bytes beside the parsed fields: a field the platform sent under a name this struct does not know stays visible in the log.
- `func (u Update) Body() (Message, error)` — Body parses the message of a message_created or message_edited update.
- `func (u Update) Pressed() (Callback, error)` — Pressed parses the callback of a message_callback update: Payload is what the button carried, CallbackID answers the press.
- `func (u Update) From() User` — From is the person an update came from: the update's own user when it carries one, the message's sender otherwise.
- `func (u Update) MessageKey() string` — MessageKey is the identity of the message an update carries. MAX sends the id of a created message inside message.body.mid and keeps the update's own message_id for other types, so the two are read in that order: a created message keyed on the update's field alone would key on an empty string and be dropped by the de-duplication that reads it.
- `func (u Update) fallbackKey() string` — fallbackKey names a message the platform left without an id: MAX sends a voice message exactly like that. Such a message must still be answered, and answered once, so the name is built from what the update does carry - it repeats only when the same person sends the same amount of text in the same second.
- `func (q QuotedMessage) InboundFiles() ([]InboundFile, error)` — InboundFiles lists the attachments of the answered message.
- `func (q QuotedMessage) ImageAttachments() ([]ImageAttachment, error)` — ImageAttachments lists the pictures of the answered message.
- `func (q QuotedMessage) Carries() bool` — Carries reports whether the answered message had anything but text.
- `func (m Message) ReplyTo() QuotedMessage` — ReplyTo is the message this one answers, when the platform says it is a reply. An empty text means the person answered something the platform described but did not quote: the caller says nothing rather than inventing the question.
- `func (m Message) InboundFiles() ([]InboundFile, error)` — InboundFiles lists every attachment of the message the gateway can fetch. A malformed one is reported through ErrBadUpdate, so the caller logs the count and carries on with the attachments that parsed.
- `func inboundFilesOf(raws []json.RawMessage) ([]InboundFile, error)` — inboundFilesOf is the one reader of attachments, shared by a message and by the message it answers: MAX describes the quoted one in the same shape.
- `func (m Message) ImageAttachments() ([]ImageAttachment, error)` — ImageAttachments lists image attachments of the message. A malformed attachment returns the images that parsed together with ErrBadUpdate, so the caller can log the count and carry on rather than drop the message.
- `func imageAttachmentsOf(raws []json.RawMessage) ([]ImageAttachment, error)` — imageAttachmentsOf is the one reader of pictures, shared by a message and by the message it answers.
- `func (u User) DisplayName() string` — DisplayName names a person in a quote or a log, preferring the card's own name and falling back to the handle.

## external/gateway/max/nopreview.go

### Functions

- `func quietLinks(text string) string` — quietLinks defuses the host-like words of text so MAX stops attaching preview cards to them, and leaves genuine http(s) links alone.
- `func defuseHosts(part string) string` — defuseHosts breaks every host-like word of a span that carries no link. A name can hold more than one dot (README.ru.md), and breaking the first one leaves ru.md behind, which MAX reads as a host just as readily, so the pass repeats until nothing host-like is left.

## external/gateway/max/outbox.go

### Types

- `type outboxEntry struct` — outboxEntry is one answer this bot owed a chat and could not deliver.
- `type outbox struct` — outbox keeps the answers that MAX refused to take. It exists because of 19.11.2026: the platform stopped answering for fifteen seconds, the turn's single POST timed out and the answer died with the socket. The journal said "answer not delivered" while the person saw silence and had to ask whether the answer existed at all. A network blip must cost a delay, not the answer, so an undelivered text is written down here and sent as soon as the bot is connected again. The file is a plain JSON list in Coddy's state directory. A missing or unreadable file is not an error to start with: an empty outbox is exactly what a bot that never lost an answer has.

### Functions

- `func (o *outbox) withLog(log *slog.Logger) *outbox` — withLog gives the outbox somewhere to say when it cannot keep what it was given. Without it a full disk or a corrupt file loses answers in silence, which is the one thing this file exists to prevent (cross-review 06.12.2026).
- `func (o *outbox) warn(msg string, args ...any)` — warn writes to the bot's journal when there is one: a test builds an outbox of its own and has nobody to tell.
- `func newOutbox(path string) *outbox { return newOutboxWith(path, nil) }` — newOutbox loads the parked answers of an earlier run. An empty path keeps the outbox in memory only, which is how a test runs it.
- `func newOutboxWith(path string, log *slog.Logger) *outbox` — newOutboxWith is newOutbox with somewhere to say what it could not read: the journal is set before the file is opened, because a corrupt file is worth a line exactly once, at the moment it is dropped (cross-review 06.12.2026).
- `func (o *outbox) add(target Target, text string)` — add parks one answer and writes the file.
- `func (o *outbox) take() []outboxEntry` — take hands back what is waiting, oldest first.
- `func (o *outbox) drop(n int)` — drop forgets the first n entries, which are the ones just delivered.
- `func (o *outbox) length() int` — length is what the journal reports when answers are parked or freed.
- `func (o *outbox) saveLocked()` — saveLocked writes the file through a temporary one and a rename, so a crash in the middle leaves the previous list rather than half of both.

## external/gateway/max/pictures.go

### Types

- `type pictureSession interface` — pictureSession is the session a chat turn runs in, as far as sending its pictures goes: which session it is, and where its bundle keeps the copies.

### Functions

- `func (s *Sender) sendPictures(sessionID string, images []session.ToolImage)` — sendPictures posts the pictures a finished call of the chat's own session showed the model (read on an image file), one message each, captioned with the file's name, so the chat sees what the agent looked at while the turn runs. The asset is a bare name inside the session's assets directory; any other spelling is not a copy this session made, and is not read. The bytes decide, not the name: a file that is no picture (replaced since the call, damaged) is not uploaded. A picture the messenger refuses is left out, and the answer still comes. A subagent's calls belong to another session and are not the chat's to see.
- `func (s *Sender) freshPicture(asset string) bool` — freshPicture reports whether this turn has not shown that picture yet. The core reports a finished call more than once, and a picture pushed on every report would fill the chat with the same face (documents.go, freshFiles, has the same story about a document on 13.12.2026).
- `func (s *Sender) postPicture(name string, data []byte) error` — postPicture stores one picture and sends it as a message of its own, captioned with its name. The timeout is per picture, so a slow upload costs one picture and not the turn.

## external/gateway/max/poll.go

### Types

- `type Handler interface` — Handler takes one update. The loop of a bot hands updates over one at a time and in the order the server sent them.

### Functions

- `func (b *Bot) PollLoop(ctx context.Context, c *Client, h Handler) error` — PollLoop reads the update stream until ctx is cancelled, handing every update to h on its own. It returns nil when ctx ends and the error of a failed poll otherwise; a page whose elements did not all parse is delivered and logged rather than returned, and is never fetched twice. The client keeps the position, so neither outcome loses it. The adapter does not call this yet: GET /updates moves the marker as soon as it succeeds, so a poll with nobody to hand the updates to would move it past messages the bot never read and lose them. Start says the same where it waits; the loop arrives in it together with the session handling it serves.
- `func (b *Bot) pollInterval() time.Duration` — pollInterval is the pause the loop keeps between two polls: the configured interval, or the one a test set to poll faster than the one-second floor of the configuration.
- `func pollLoop(ctx context.Context, c *Client, h Handler, interval time.Duration, log *slog.Logger) error` — pollLoop is PollLoop over an interval given outright, so a test can poll faster than the configuration allows.

## external/gateway/max/reask.go

### Functions

- `func (b *Bot) reaskQuestion(ctx context.Context, in inbound, sessionID string)` — reaskQuestion asks this chat a question that is already waiting for an answer elsewhere. It reports nothing: the card is a courtesy of the switch, and a chat that cannot be asked must not fail a switch that otherwise worked.
- `func reaskText(q session.WaitingQuestion) string` — reaskText is the question as the card shows it: the header and the words of the question, without the options - they are listed under it by listedQuestion.
- `func (b *Bot) settleReask(c *Client, messageID, text, note string)` — settleReask ends the card: it says how the question ended and loses its keyboard, so no option of it can be pressed again.
- `func (b *Bot) reaskPermission(ctx context.Context, in inbound, sessionID string)` — reaskPermission asks this chat a permission prompt that is already waiting elsewhere. It reports nothing: the card is a courtesy of the switch, and a chat that cannot be asked must not fail a switch that otherwise worked.
- `func reaskPermissionText(p session.WaitingPermission) string` — reaskPermissionText is the prompt as the card shows it: what the tool call is going to do, without the options - they are listed under it by listedQuestion.

## external/gateway/max/replyquote.go

### Functions

- `func (b *Bot) replyNote(in inbound) string` — replyNote tells the agent which message the person is answering. Until 01.12.2026 it was never told. MAX sends the quoted message inside the reply itself - identifier, sequence and text - and the adapter's message structure named none of it, so the quotation was dropped on the way in: an answer to a message written a week earlier arrived as a sentence out of nowhere, and the agent guessed at the question instead of reading it. The person, meanwhile, saw the quotation in their own client and had every reason to think the bot could see it too. Text was the whole story until 05.12.2026, when the same gap turned up one shape further: a reply to a photograph carries no text at all, only the picture inside the quotation. The agent was told nothing, the answer said nothing about the picture, and the person had to point it out. Now the note names the answered attachment, and the file itself rides into the turn (dispatch.go) - so "this one" means the picture they quoted. Like the identity note, this rides in the surface system prompt rather than in the message text: what the person wrote stays exactly as written, and the quotation is a fact about the message, not words put into their mouth.
- `func (b *Bot) quotedFilesNote(in inbound) string` — quotedFilesNote speaks about an answered message that had no text at all. It says whether the file is in hand, because a promise the agent cannot keep is worse than a plain "only the words reached me".
- `func quotedFileNames(files []InboundFile) string` — quotedFileNames names the attachments of the answered message the way a person reads them: "снимок «photo_54744768630.webp»".
- `func quotedBlock(saved []savedFile) string` — quotedBlock lists the files of the answered message apart from the person's own attachments. Two sets of files in one turn are told apart by their heading: without it the agent takes the quoted picture for a new one, and a question about "this" reads as a question about nothing.

## external/gateway/max/resume.go

### Types

- `type sessionLister interface` — sessionLister is the part of the session manager /resume needs. It is claimed by a type assertion rather than added to SessionRunner, so a runner that only runs turns keeps working and the menu says it cannot list.
- `type sessionOriginReader interface` — sessionOriginReader reports where a session was started without loading it (session.Manager.SessionOrigin).
- `type turnActiveChecker interface` — turnActiveChecker reports whether a session runs a turn in this process (session.Manager.SessionTurnActiveInProcess).
- `type resumeMenu struct` — resumeMenu is one page of the keyboard with the text above it.

### Functions

- `func (b *Bot) handleResume(ctx context.Context, in inbound, key, args string)` — handleResume lists the conversations to switch to, or switches to the one a query names.
- `func (b *Bot) handleResumeAction(ctx context.Context, c *Client, u Update, rest string) error` — handleResumeAction answers a tap on the resume keyboard: a page turn redraws the menu in place, a session pick binds the chat and replaces the menu with the confirmation, so the keyboard does not outlive the choice.
- `func (b *Bot) confirmResume(ctx context.Context, c *Client, u Update, in inbound, row acp.SessionListInfo)` — confirmResume writes the confirmation of a switch into the message the tap came from, so the menu and the choice do not linger as two messages. A press that carries no message to rewrite is answered with a message of its own.
- `func (b *Bot) resumeSession(ctx context.Context, c *Client, in inbound, id string)` — resumeSession switches the chat of in to id, when only the id is known.
- `func (b *Bot) resumeSessionRow(ctx context.Context, in inbound, row acp.SessionListInfo) (string, [][]Button)` — resumeSessionRow switches the chat of in to row and returns what the chat is now on, with a keyboard that takes the menu away. It posts nothing: the caller sends the text as a message of its own or writes it into the message the choice came from, so a tap on a menu leaves one message behind and not two. The session is loaded first: a bundle that cannot be read is reported here, and the mapping is left as it was, so the chat keeps the conversation it had.
- `func (b *Bot) holdConversation(key, sessionID string)` — holdConversation makes the chat hold the conversation, and starts watching it in the same breath. The two belong together: a conversation a chat holds but nothing watches cannot answer here, because a turn started in another window or by a service writes into the conversation and only the watcher carries its answer to the chat. Until 24.11.2026 the switch to a quiet conversation armed nobody, so the answer the voice service posted in 13:05 never reached MAX.
- `func (b *Bot) busyNoteFor(sessionID string) string` — busyNoteFor says what a busy session is busy with. A turn standing still on a question is not work: the person is the one being waited for, and telling them "work is going on" hides the only thing they can do about it.
- `func (b *Bot) reaskAfterSwitch(ctx context.Context, in inbound, sessionID string)` — reaskAfterSwitch asks the chat the question the session is waiting for, once the switch has said its own words: a question that arrives before the card it belongs to reads as if the chat had been waiting all along (reask.go).
- `func (b *Bot) resumeMenu(rows []acp.SessionListInfo, current string, page int, query string) resumeMenu` — resumeMenu lays out one page of the keyboard over rows: a button per session, the chat's current one marked, and a navigation row when there is more than one page. With a query the rows are the matches and there is no navigation - the query does not fit the callback payload, so a second page could not be asked for - and the text says how many matched instead; a narrower query is the way to the rest.
- `func resumePageCallback(page int) string` — resumePageCallback is the payload of one navigation arrow.
- `func (b *Bot) listSessions(ctx context.Context) ([]acp.SessionListInfo, error)` — listSessions asks the server for the sessions it keeps, newest first. No folder narrows the list: a chat has no working directory of its own, so it sees what a console connected to this server would see.
- `func (b *Bot) sendResumeMenu(ctx context.Context, c *Client, in inbound, menu resumeMenu)` — sendResumeMenu posts the menu into the chat of in.
- `func (b *Bot) resumeReply(ctx context.Context, c *Client, in inbound, text string)` — resumeReply posts one plain message into the chat of in. A confirmation is read on a phone: it carries no markup, so nothing is left unrendered there.
- `func (b *Bot) callbackInbound(u Update, cb Callback) inbound` — callbackInbound reads the chat, the person and the kind of chat out of a callback update: a press carries the message it was made on, and MAX puts the ids in different places for a message and for a press.
- `func (b *Bot) sessionKey(in inbound) string` — sessionKey is the key the chat-to-session map holds for in.
- `func matchResumeSessions(rows []acp.SessionListInfo, query string) []acp.SessionListInfo` — matchResumeSessions returns the sessions query names: the one whose id it is, or otherwise every one whose id starts with it or whose title contains it, case-insensitively. A query is what a person types from memory, so it is read loosely; the exact id is checked first, byte for byte, because an id spelled in full can be nothing else.
- `func resolveResumeCallback(rows []acp.SessionListInfo, payload string) (acp.SessionListInfo, bool)` — resolveResumeCallback maps the payload of a session button back to a row of the current listing. A session deleted since the keyboard was sent resolves to nothing, which is a better answer than binding the chat to a bundle that is gone.
- `func (b *Bot) resumeButtonLabel(row acp.SessionListInfo, current bool) string` — resumeButtonLabel is what a session button shows: the mark of the chat's current conversation, the sign of the surface the session came from, and its title - or the id of a session that has none yet.
- `func (b *Bot) resumeLabel(row acp.SessionListInfo) string` — resumeLabel names a session in prose and on a button: its title, or the id of a session that has none yet, with the sign of where it came from.
- `func (b *Bot) originMark(sessionID string) string` — originMark is the sign of the surface a session came from: a plane for a conversation held in Telegram, a globe for one opened here or in the web UI, a speech bubble for any other messenger. A conversation of this gateway carries no sign - the menu around it already says where it is - and a session whose origin nothing can report stays unmarked rather than being guessed at.
- `func (b *Bot) turnActive(sessionID string) bool` — turnActive reports whether the session runs a turn in this process.
- `func resumeSettingsLine(cfg *config.Config, st *session.State) string` — resumeSettingsLine names what a resumed session runs on, as it keeps it: its model and its mode. It is the session's own, never the model last picked on this bot, which only a fresh chat starts on.
- `func rowTitle(row acp.SessionListInfo) string` — resumeTitle names a session in prose: its title, or a short form of the id of one that has none yet.
- `func shortSessionID(id string) string` — shortSessionID is the readable head of an id, for a session with no title yet: enough to recognise it, short enough for a button.
- `func truncateRunes(s string, n int) string` — truncateRunes cuts s to at most n runes, ending it with an ellipsis when it was longer. Counting runes, not bytes, keeps a Cyrillic title from being cut inside a character.

## external/gateway/max/sender.go

### Types

- `type Sender struct` — Sender implements acp.UpdateSender for one turn in one chat.
- `type presses struct` — presses holds the prompts waiting for a button press, keyed by the token their buttons carry. The zero value is ready to use, so a Bot carries one without a constructor.
- `type pressAnswer struct` — pressAnswer is what a prompt got: the place of the pressed option, a request for a written answer, the written answer itself, or the end of the wait when nobody will answer any more.
- `type press struct` — press is one prompt waiting for its answer: who it was asked of, the options it offered, whether it now waits for a written answer, and the channel its answer arrives on.

### Functions

- `func (s *Sender) Detach() { s.detached.Store(true) }` — Detach stops the turn from writing into its chat. The turn itself is not cancelled: it belongs to its own session, and the session keeps the answer.
- `func (s *Sender) isDetached() bool { return s.detached.Load() }` — isDetached reports whether the chat of this turn now belongs to another conversation.
- `func (s *Sender) sessionID() string` — sessionID names the session of this turn, for the log.
- `func (b *Bot) newSender(ctx context.Context, c *Client, target Target) *Sender` — newSender is the sender of one turn in one chat. Step 5 hands it to the session manager; nothing calls it from Start.
- `func chatRef(target Target) int64` — chatRef is the id a chat entry is written under: the chat id itself, and for a direct chat, where the platform leaves ChatID empty and names only the person, the person's own id - which is the number that chat's entry carries.
- `func (s *Sender) SendSessionUpdate(sessionID string, update interface{}) error` — SendSessionUpdate handles the agent's streaming events.
- `func outgoingAnswer(text string) string` — outgoingAnswer is answer text as a chat can show it: the placement markers of shared files exist for the web UI, which draws the artifact card where the marker stands, and no messenger renders them. The strip runs on the whole text at once, never on each accumulated chunk - a strip trims whitespace, and doing it per chunk would eat the spaces and newlines between chunks and glue words together. The stored message keeps its markers: only the way out is stripped.
- `func (s *Sender) post(text string) bool` — post sends a message of its own: a note that does not belong to the answer. It travels the answer's road: cut at the platform's limit, retried while the platform is briefly quiet, parked when the refusal will stand. Until 22.11.2026 it did none of that - the mirrored answer of a turn started in the browser went out as one text of 11 562 units, MAX answered "Field 'text' size (11562) must be at most 4000", and two answers of that evening (17:46 and 17:48) left nothing in the chat but a warning in the log.
- `func (s *Sender) closeSegment()` — closeSegment takes what the model said before a tool call and sends it as its own line, then starts the next one empty. Until 12.12.2026 the whole turn went out as one closing answer, and the steps the browser shows as separate notes ("проверю, есть ли dot", "нет прав sudo, попробую иначе") were glued to the answer the person was waiting for. The person asked for the browser's way. A group gets none of them (hideTools, config.ToolCardsHidden): a step names what the machine is doing and often the paths and commands it touches, which is exactly why the cards are kept out of a group. The text is remembered in that case, so a turn whose answer came before its last call still has something to say there (Flush).
- `func toolCallFailed(status string) bool` — toolCallFailed reports whether a status says the call did not run to the end. Pending and in_progress are still on their way and completed is done; every other status - failed, cancelled, a refusal - is a call the turn went on without.
- `func (s *Sender) tellFailure()` — tellFailure says the line once per turn: a turn that loses three calls is still one turn with one problem to report.
- `func (s *Sender) Flush()` — Flush posts the answer of the turn as its closing messages, continued in further messages when it does not fit in one. Everything the turn did went out before this, so the answer is the last thing the chat receives.
- `func (s *Sender) deliver(ctx context.Context, text string)` — deliver posts one piece of the answer. The pieces go out in order, one after another, so the closing answer reads the way the turn wrote it.
- `func (s *Sender) sendPiece(ctx context.Context, text, what string) bool` — sendPiece is the last road of every message out, an answer and a line of the gateway's own alike. One attempt used to be all an answer got: on 19.11.2026 an answer written in thirteen seconds died because the platform went quiet for fifteen, so the retry and, failing that, the outbox are what turn a blip into a delay instead of silence (delivery.go). The label only names the sender in the log - "answer not delivered" or "line not delivered".
- `func (s *Sender) refusalOfNonAdmin(token, status string, items []acp.ToolCallResultItem)` — refusalOfNonAdmin says in the journal what a restricted turn was stopped at: the tool, the status the core gave the call and the first line of what came back. Only a turn of somebody who is not the bot's admin is written - a failed call in an ordinary turn is the agent's own business, and a journal nobody can read is worse than none.
- `func firstLine(text string) string` — firstLine is the first line of a text, cut to what a journal line can hold.
- `func permissionModeOf(params acp.PermissionRequestParams) string` — permissionModeOf is the mode a permission request was asked under: the mode of the agent that asks (a subagent narrows its own below the session's), else the mode of the session the turn runs in. Both empty means the caller did not say, and the request is a question.
- `func (s *Sender) RequestPermission(ctx context.Context, params acp.PermissionRequestParams) (*acp.PermissionResult, error)` — RequestPermission asks the chat about a tool call of a subagent, with one button per option, and waits for the press. What the chat's own agent asks is allowed without asking: the operator who configured the bot decided that, which is what the mode stamped on the request says.
- `func (s *Sender) RequestQuestion(ctx context.Context, params acp.QuestionRequestParams) (*acp.QuestionResult, error)` — RequestQuestion posts the question and, when it offers options, waits for one of them to be pressed. A question without options has no form here: it goes out as text and the person answers with their next message, which is why such a question contributes no answer.
- `func (s *Sender) askOptions(ctx context.Context, text string, options []string) (int, bool)` — askOptions posts text with one button per option and waits for a press. It answers with the place of the pressed option and true, or -1 and false when nobody pressed anything before the turn ended. The message is settled either way: it says how the prompt ended and loses its keyboard, so no button of a finished prompt can be pressed again.
- `func (s *Sender) askChoice(ctx context.Context, text string, buttons, spoken []string, written bool) (pressAnswer, bool)` — askChoice is askOptions for a prompt whose buttons are shorter than the options they stand for: the settled message names the chosen option in full, so the note does not say "✅ B". With written set it also offers to take the answer as a written message: the browser has a field for that, and the chat must not be poorer than the browser.
- `func customAnswerRow(token string) []Button` — customAnswerRow is the row under the options that turns the prompt into one waiting for a written answer.
- `func listedQuestion(text string, options []string) string` — listedQuestion puts every option under the question, so the whole text of an option is readable where the platform cuts a button's own label down to a word.
- `func optionLetters(n int) []string` — optionLetters names the options A, B, C ... and numbers them past the alphabet, so a prompt of any size still has a button per option.
- `func endedNote(ctx context.Context) string` — endedNote says how a prompt nobody pressed ended. A prompt withdrawn because the same question was answered on another surface says so: "Больше не жду" would read as if the person had let it pass.
- `func (s *Sender) settle(messageID, text, note string)` — settle ends a prompt: the message keeps its text, says how it ended and loses its keyboard (an empty attachments list is how an edit takes one away).
- `func (b *Bot) HandleCallback(ctx context.Context, c *Client, u Update) error` — HandleCallback answers a button press: it confirms the press, so the button stops spinning for whoever pressed it, and hands the choice to the prompt that waits for it. A model-keyboard press changes the session's model and edits the menu in place. A press that belongs to no prompt and no model menu - a stale message whose turn has ended, a payload this bot never wrote - is confirmed too: a button the bot will not act on must not keep the keyboard of the messenger waiting. Step 5 calls this from the poll loop; nothing calls it from Start.
- `func (b *Bot) handleDetailsAction(ctx context.Context, c *Client, u Update, payload string) error` — handleDetailsAction opens a tool call into the message that carries it, turns its pages, or folds it back to one line. The message is edited in place, so the chat keeps one message per call instead of one per page it was read on.
- `func (b *Bot) handleModelAction(ctx context.Context, c *Client, u Update, cb Callback) (string, error)` — handleModelAction resolves and applies a model-button press. It returns the notification shown to the presser, or an error if the update is incomplete.
- `func (b *Bot) resolvePress(u Update, cb Callback) (string, bool)` — resolvePress gives a press to the prompt behind its payload and answers with the notification the presser sees: the label of the button that was pressed, or "" when the press belongs to no prompt that still waits.
- `func pressedBy(u Update, cb Callback) User` — pressedBy is the person who pressed a button: MAX puts them in the callback itself. The update's own user is the fallback, and the message the keyboard sits on is no help at all - the bot wrote it, so a press read from the message came back as the bot and every press was refused as somebody else's.
- `func (p *presses) offer(target Target, options []string) (string, chan pressAnswer)` — offer registers a prompt under a fresh token and returns the token and the channel the answer arrives on.
- `func (p *presses) drop(token string)` — drop withdraws a prompt nobody waits for any more.
- `func (p *presses) resolve(token string, index int, userID int64) (string, bool)` — resolve hands a press to the prompt behind token and answers with the label of the option it chose. It refuses a token nobody waits for, an option the prompt never offered, a prompt already answered, and a press from somebody other than the person a private prompt was asked of; a press in a shared chat is anybody's, since the session there is shared.
- `func (p *presses) arm(token string, userID int64) bool` — arm turns a prompt into one waiting for a written answer: the person pressed the button that says they will write it, and the prompt stays behind to take that message.
- `func (p *presses) armed(userID int64) bool` — armed reports whether this person was told to write the answer to a prompt.
- `func (p *presses) disarm(userID int64)` — disarm withdraws the wait for a written answer: a command is never an answer, and the prompt a person walked away from must not swallow their next question.
- `func (p *presses) write(userID int64, text string) bool` — write hands the message a person typed to the prompt that waits for it. It answers false when no prompt of this person waits for a written answer, and the message goes on to be an ordinary one.
- `func newPromptToken() string` — newPromptToken is the unguessable key of one prompt. A press carries it back and a token nobody waits for is refused, so it is drawn from the system random source rather than counted.
- `func optionRows(token string, options []string) [][]Button` — optionRows lays options out as an inline keyboard, one button per option and at most maxButtonsPerRow in a row. Every payload names the prompt and the place of the option, which is what a press is resolved with.
- `func optionText(name, fallback string, index int) string` — optionText names one option: its own name when it has one, the fallback otherwise. A button cannot be empty - MAX would refuse the keyboard - and an option nobody named is better pressed by its place than not at all.
- `func permissionText(params acp.PermissionRequestParams) string` — permissionText is what the chat is asked about.
- `func questionText(q acp.QuestionPrompt) string` — questionText is what a question says: its header, when it has one, above the question itself.
- `func previewText(text string, limit int) string` — previewText is the tail of the answer, as the live message shows it.
- `func splitText(text string, limit int) []string` — splitText cuts text into the pieces one message each: no piece is longer than limit in the units MAX itself counts (UTF-16 code units, see textUnits). A rune count would not do - 4000 emoji are 8000 units, and the platform refuses the whole message with "Field 'text' size (8000) must be at most 4000". The count is taken on what actually leaves the machine, not on the text as written. Client.Send passes the text through quietLinks, which puts a zero-width space after every dot of a host-like word so MAX stops drawing preview cards and blue links; each of those is one more unit for the platform. Measuring the raw text therefore let a piece of 3 967 units arrive as 4 009 and be refused - the answer of 22.11.2026 that sat in the outbox and could never go out, because the dot count of a technical answer is not a rounding error. Pieces prefer a paragraph break, then a line break, then a space, and never cut a rune in two. They hold the whole text between them: an answer that does not fit in one message continues in the next instead of being truncated.
- `func sentUnits(text string) int` — sentUnits is how many units MAX counts for text it is given: the UTF-16 length of the text after quietLinks has done its work, which is exactly what Client.Send puts in the body.
- `func clipSent(text string, budget int) string` — clipSent cuts text down to budget units of the form that is actually sent, ending with an ellipsis when anything had to go. It is what a caption or a card body asks for: a rune count there let the platform refuse the message (cross-review 06.12.2026).
- `func unitsFitForSend(r []rune, budget int) int` — unitsFitForSend is the length of the longest prefix of r whose sent form the platform counts as no more than budget units. The first guess is the raw fit; every defused dot then costs one more unit, so the cut moves back by the overrun and the guess is repeated until it holds. At least one rune is always taken, so a caller walking the text cannot stand still.
- `func unitsFit(r []rune, budget int) int` — unitsFit is the length of the longest prefix of r that the platform counts as no more than budget units. At least one rune is always taken, so a caller walking the text cannot stand still.
- `func lastBreak(r []rune) int` — lastBreak is where a piece ends: the last paragraph break, line break or space in the run up to the limit - never before its middle, so a piece is not cut shorter than it has to be - or the limit itself when the text has no break in it.

## external/gateway/max/stop.go

### Functions

- `func (b *Bot) handleStop(ctx context.Context, in inbound, key string)` — handleStop ends the turn of this chat at once, together with what is waiting behind it. Waiting messages would start a new turn the moment the stopped one returns, which reads as if the stop did nothing.
- `func (b *Bot) markStopped(key string)` — markStopped records that the person ended the turn of this chat.
- `func (b *Bot) personStopped(key string) bool` — personStopped reports whether the person ended the running turn, and forgets it once asked: the next turn of the chat is nobody's stop but its own.
- `func stopNote(running bool, dropped int) string` — stopNote says what was stopped and how much of the queue went with it.
- `func countMessages(n int) string` — countMessages spells a number of messages the way the rest of the bot does.
- `func (b *Bot) registerTurn(key string, cancel context.CancelFunc)` — registerTurn puts the turn of key on record, so /stop can end it from the intake path of another goroutine.
- `func (b *Bot) unregisterTurn(key string)` — unregisterTurn forgets a turn that ended on its own.
- `func (b *Bot) turnOurs(key string) bool` — turnOurs reports whether the turn of this chat was started through the gateway. A turn of the same process that is not on record here was started in another window, and its answer has to be fetched into the chat (lateanswer.go).
- `func (b *Bot) cancelTurn(key string) bool` — cancelTurn ends the turn of key and reports whether there was one to end.
- `func (b *Bot) dropQueued(key string) int` — dropQueued takes back what waits in the worker queue of this chat. The worker counts every accepted job in inFlight, so a dropped one is released here.

## external/gateway/max/tooldetails.go

### Types

- `type toolDetail struct` — toolDetail is one call: what was run and what came back.
- `type detailStore struct` — detailStore keeps the calls a chat may expand, keyed by the token their buttons carry. The zero value is ready to use.
- `type cardState struct` — cardState is one card of a turn: the message it became, the ways its button works, and how many times its call came.

### Functions

- `func (s *detailStore) put(d toolDetail) string` — put stores a call and returns the token its button carries.
- `func (s *detailStore) setBody(token, body string)` — setBody puts what a call returned into the stored entry. A call whose token has already been dropped is left alone: its button is stale by then, and a press on it says so.
- `func (s *detailStore) get(token string) (toolDetail, bool)` — get returns the stored call.
- `func (s *detailStore) setFold(token, note string) (toolDetail, bool)` — setFold keeps how many times the call came in this turn and answers with the entry as it now reads. The count belongs to the entry: the message is rebuilt from it on every press, so a count written only into the message was gone after the first «Подробности».
- `func (s *detailStore) setCommand(token, command string) bool` — setCommand puts what a call was made with into the stored entry, and reports whether the entry took it: the call reports its arguments once, and a second report must not rename a message that already stands in the chat.
- `func (s *detailStore) setTitle(token, title string) bool` — setTitle names a call again, and reports whether the entry changed: the platform reports one call twice - as it starts and with what it was made with - and the later report must rename the card standing in the chat instead of adding a second one above it (02.12.2026: every command arrived as «⚙️ browser» with the command below it).
- `func detailsHead(d toolDetail) string` — detailPages cuts a call's output into pages that each fit one message, preferring to end a page on a line break so a line is not split in two. detailsHead is what stands above the output of an opened call: the call's one line, the repeat count when there is one, and the command in full when the one-line title had to shorten it. The head is measured before the output is cut, so the two together fit one message (cross-review 06.12.2026).
- `func detailPages(d toolDetail) []string` — _no description in the code_
- `func sentCut(r []rune, limit int) int` — sentCut is how many runes of r fit in limit units of the form that is sent, preferring to stop after a line break in the second half so a page reads as whole lines. It cuts, it does not trim.
- `func detailsCallback(token string, page int) string` — detailsCallback builds the payload of one details button: page 0 opens the call, a positive page turns to that page, pageCollapsed folds it again.
- `func icon(d toolDetail) string` — detailsView renders what a details press shows: the command, one page of its output, where in the output the page is, and the buttons that turn the pages. The collapsed form is the one-line message the call started as. icon is what leads an entry's view: the gear of a tool call unless the entry named its own.
- `func buttonText(d toolDetail) string` — buttonText is what a folded entry offers: the details button unless the entry named its own.
- `func detailsView(token string, d toolDetail, page int) (string, [][]Button)` — _no description in the code_
- `func detailTitle(d toolDetail) string` — detailTitle is the one line a call is called by: what it ran once the arguments are known, the tool's name until then.
- `func oneLine(s string) string` — oneLine folds a command into one line, so the collapsed message stays a single line however the command was written.
- `func callArguments(items []acp.ToolCallResultItem) (string, bool)` — callArguments reads what a call was made with out of the update the agent sends when the call starts: the arguments travel as that update's text, so the chat can name a call the way the web does. It reports false for output that happens to be JSON but names none of the arguments.
- `func (s *Sender) postDetails(callID, token, title string) string` — postDetails puts one call into the chat with the button that opens it.
- `func (s *Sender) countCard(token, text string, buttons [][]Button) (*cardState, bool)` — countCard decides whether the card of this call goes out. A text already seen in this turn folds into the card that holds it; past cardCap the rest are only counted, so one turn cannot fill a chat however hard the tool loops.
- `func (s *Sender) cardNames(first string, tokens []string) []string` — cardNames lists up to three calls that folded into one card and are not the one the card is named by, so the count line says what actually ran.
- `func (s *Sender) foldCards(ctx context.Context)` — foldCards closes the cards of a finished turn: the card of a call that came more than once is edited to carry the count, and the calls the cap swallowed are named in one line. Neither adds a second card for the same call.
- `func repeatedTimes(n int) string` — repeatedTimes names how often a call came after the first time, in the words a reader expects: «ещё 1 раз», «ещё 3 раза», «ещё 7 раз».
- `func timesWord(n int) string` — timesWord is the Russian plural of «раз» for a count.
- `func stepsWord(n int) string` — stepsWord is the Russian plural of «шаг» for a count.
- `func (s *Sender) renameDetails(token, mid string)` — renameDetails puts the command into the message the call already has, so the chat names a call by what it ran rather than by the tool that ran it, and gains no extra message for it.
- `func toolCallBody(items []acp.ToolCallResultItem) string` — toolCallBody is what a tool call returned, as the ACP update carries it.
