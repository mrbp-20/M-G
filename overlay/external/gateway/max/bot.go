//go:build gateway || gateway.max

package max

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/EvilFreelancer/coddy-agent/external/gateway/proxyutil"
	"github.com/EvilFreelancer/coddy-agent/external/gateway/sessionstore"
	"github.com/EvilFreelancer/coddy-agent/internal/acp"
	"github.com/EvilFreelancer/coddy-agent/internal/config"
	"github.com/EvilFreelancer/coddy-agent/internal/session"
)

const (
	adapterName    = "max"
	workerQueueCap = 32 // max queued messages per session
)

// SessionRunner is what the bot needs from the session manager;
// session.Manager satisfies it.
type SessionRunner interface {
	EnsureHTTPSession(ctx context.Context, sessionID string, defaultCWD string) (*session.State, error)
	HandleSessionPromptWithSender(ctx context.Context, params acp.SessionPromptParams, sender acp.UpdateSender, opts *session.PromptRunOpts) (*acp.SessionPromptResult, error)
	ForgetLiveSession(sessionID string)
	HandleSessionSetConfigOption(ctx context.Context, params acp.SessionSetConfigOptionParams) (*acp.SessionSetConfigOptionResult, error)
	// HandleSessionCancel is the cancel the web UI and the CLI use: the session
	// marks the turn as the person's own stop, so the core ends it quietly
	// instead of reporting a generation that was interrupted (stop.go).
	HandleSessionCancel(params acp.SessionCancelParams)
	Cfg() *config.Config
}

// Bot is the MAX gateway adapter: the bot's settings, the connection it makes
// at Start, and the dispatch of incoming updates into Coddy sessions. Name
// and Start are the whole of gateway.Adapter, satisfied structurally -
// importing external/gateway here would be a cycle, since that package builds
// this one in serve_max.go.
type Bot struct {
	cfg    *config.MaxGatewayConfig
	runner SessionRunner
	cwd    string
	log    *slog.Logger
	store  *sessionstore.Store
	mirror session.TurnMirror

	// sent remembers what this bot just posted, so the same line cannot arrive
	// in a chat twice when two paths of one turn reach the same place.
	sent *dupGuard

	// watchMu guards watching: the conversations whose transcript is watched
	// for answers of turns this bot did not start (chatwatch.go).
	watchMu sync.Mutex
	// watchPause is how often a watcher reads its conversation. Zero means
	// chatWatchPause; a test sets a faster beat of its own.
	watchPause time.Duration
	// watchGrace is how long a watcher stays quiet after a turn of the same
	// conversation stopped running. Zero means chatWatchGrace; a test sets its
	// own to keep the window it proves short.
	watchGrace time.Duration
	// watchCtx is the context the watchers live in: the one Start got, so a stop
	// ends intake first and the watchers second. Guarded by mu.
	watchCtx context.Context
	watching map[string]context.CancelFunc
	// selfPosted remembers the answers this bot delivered itself, so the watcher
	// does not post them a second time.
	selfPosted *postedTexts
	// turnEnd remembers how far into each conversation this bot's own turns have
	// already delivered, so the watcher never repeats the block the transcript
	// keeps for them (chatwatch.go).
	turnEnd *turnMarks
	// chatIDs is the MAX chat id each store key is written in, learned from
	// inbound messages: the "typing…" hint of a turn started on another surface
	// is posted to a chat id, and a private conversation's key carries the person
	// rather than the chat (mirror.go).
	chatIDsMu sync.Mutex
	chatIDs   map[string]int64

	// groups is the group policy of this build: a build with gateway.max.groups
	// admits a group only when the configuration names it with a path and an
	// access level, a build without the tag refuses every group and refuses to
	// start when the configuration expects one. One field, two bodies, no
	// question anywhere else about which build this is.
	groups *groupGate

	// cursorPath is the file the poll marker is kept in, so a restart resumes
	// where the bot stopped. It is a path in Coddy's state directory and never
	// the working directory or a temporary one: serve_max.go builds it from
	// the sessions root. Empty keeps the marker in memory only.
	cursorPath string

	// outbox keeps the answers MAX did not take (outbox.go): a network blip is
	// a delay, not a lost reply. nil means nothing is parked, which is how a
	// test and a bot without a state directory run.
	outbox *outbox
	// pollEvery, when set, replaces the configured poll interval; tests poll
	// faster than the one-second floor of the configuration.
	pollEvery time.Duration
	// asked holds the prompts waiting for a button press, keyed by the token
	// their buttons carry (sender.go). Its zero value is ready to use.
	asked presses
	// details keeps the tool calls a chat may open (tooldetails.go), so a press
	// after the turn ended still finds what the command was and what it said.
	// Its zero value is ready to use.
	details detailStore
	// reasks remembers the questions already asked in a chat after a switch, so a
	// second /resume cannot ask the same one twice (reask.go).
	reasks *seenIDs
	// reaskEvery, when set, replaces how often a re-asked card checks that its
	// question still waits; tests watch the card without waiting seconds.
	reaskEvery time.Duration
	// transcript reads a session's messages for the history card a switch posts
	// (history.go). Nil leaves a switch as it was: the confirmation alone.
	transcript transcriptReader
	// burst holds the messages of a chat for a moment, so a text and the
	// picture sent with it run one turn (burst.go). bursts builds it on first
	// use, and burstWindow is the wait, for tests.
	burst       *burstBuffer
	burstWindow time.Duration
	// typingEvery is how often the "typing…" hint is renewed while a turn
	// runs; zero takes the production interval, and a test sets it short
	// (dispatch.go, typingKeepAlive).
	typingEvery time.Duration

	// Who the bot is in the messenger, read once at Start.
	selfID int64
	name   string

	mu         sync.Mutex
	client     *Client
	httpClient *http.Client
	turnCtx    context.Context
	stopping   bool
	workers    map[string]chan workerJob

	inFlight sync.WaitGroup

	// seen remembers recently handled message ids, so a message MAX delivered
	// twice runs one turn.
	seen *seenIDs

	// active holds the senders of the turns in flight, so a chat that is
	// switched to another conversation stops receiving the turn that no longer
	// belongs to it (resume.go, sender.go).
	activeMu sync.Mutex
	active   map[*Sender]Target
	// ownTurns counts the turns of this bot in flight by conversation. The core
	// wraps a turn's sender for the other surfaces (session.Mirror), so a type
	// assertion cannot tell a turn this bot started from one it only follows -
	// on 13.12.2026 that made the chat a second road for its own turn
	// (mirror.go, MirrorTurn).
	ownTurns map[string]int

	// running holds the cancellation of the turns in flight, by session key, so
	// /stop ends one the moment it arrives instead of waiting behind it
	// (stop.go).
	runningMu sync.Mutex
	running   map[string]context.CancelFunc
	// stoppedKeys names the chats whose turn the person ended with /stop: the
	// core still returns an error when a turn is cut before its first token, and
	// that error is nobody's business but the log's (stop.go, dispatch.go).
	stoppedKeys map[string]bool
}

// trackSender remembers a turn in flight.
func (b *Bot) trackSender(s *Sender) {
	b.activeMu.Lock()
	if b.active == nil {
		b.active = make(map[*Sender]Target)
	}
	b.active[s] = s.target
	if id := s.turnSession; id != "" {
		if b.ownTurns == nil {
			b.ownTurns = make(map[string]int)
		}
		b.ownTurns[id]++
	}
	b.activeMu.Unlock()
}

// untrackSender forgets a turn that ended.
func (b *Bot) untrackSender(s *Sender) {
	b.activeMu.Lock()
	delete(b.active, s)
	if id := s.turnSession; id != "" && b.ownTurns != nil {
		if n := b.ownTurns[id] - 1; n > 0 {
			b.ownTurns[id] = n
		} else {
			delete(b.ownTurns, id)
		}
	}
	b.activeMu.Unlock()
}

// ownTurn reports whether a turn this bot started is running in the session.
// The mirror reads it instead of the sender's type: the core hands the mirror a
// wrapper, and a wrapper of our own turn is still our own turn (mirror.go).
func (b *Bot) ownTurn(sessionID string) bool {
	if sessionID == "" {
		return false
	}
	b.activeMu.Lock()
	defer b.activeMu.Unlock()

	return b.ownTurns[sessionID] > 0
}

// detachChat stops the turns of a chat that no longer owns them: after a switch
// to another conversation they keep running in their own sessions, where the web
// UI still shows them, but they stop writing into the chat. Only a document
// still goes out, because it was asked for here (documents.go).
func (b *Bot) detachChat(chat Target, keep string) int {
	b.activeMu.Lock()
	defer b.activeMu.Unlock()

	stopped := 0
	for s, target := range b.active {
		if target != chat {
			continue
		}
		if s.files != nil && s.files.GetID() == keep {
			continue
		}
		s.Detach()
		stopped++
	}

	return stopped
}

type workerJob struct {
	in  inbound
	key string
}

// New returns a MAX adapter reading cfg, keeping its poll marker in cursorPath
// and the chat-to-session map in storePath; "" for either keeps it in memory
// only. The logger is expected to be tagged with the gateway.max component,
// which serve_max.go does.
func New(cfg *config.MaxGatewayConfig, runner SessionRunner, cwd string, log *slog.Logger, storePath, cursorPath string, mirror session.TurnMirror) *Bot {
	if mirror == nil {
		mirror = session.NopTurnMirror{}
	}
	return &Bot{
		cfg:        cfg,
		runner:     runner,
		cwd:        cwd,
		log:        log,
		store:      sessionstore.NewPersisted(storePath),
		mirror:     mirror,
		sent:       newDupGuard(),
		selfPosted: newPostedTexts(),
		turnEnd:    newTurnMarks(),
		watchGrace: chatWatchGrace,
		cursorPath: cursorPath,
		groups:     newGroupGate(cfg, log),
		workers:    make(map[string]chan workerJob),
		seen:       newSeenIDs(4096),
		reasks:     newSeenIDs(64),
	}
}

// notifyAdmins sends one message to every admin of the bot, each in their own
// chat. One admin's failure does not stop the others, and a failure is said in
// the log rather than swallowed.
func (b *Bot) notifyAdmins(ctx context.Context, text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	c := b.connectedClient()
	if c == nil {
		b.log.Warn("max: admins not told", "reason", "no connected client")

		return
	}
	sent := 0
	for _, id := range b.cfg.Admins {
		if id == 0 {
			continue
		}
		sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), actionTimeout)
		_, err := c.Send(sctx, Outgoing{Target: Target{UserID: id}, Text: text})
		cancel()
		if err != nil {
			b.log.Warn("max: admins not told", "admin", id, "error", err)
			continue
		}
		sent++
	}
	b.log.Info("max: admins told", "admins", sent)
}

// groupProblemRunes keeps the startup letter inside one MAX message.
const groupProblemRunes = 1200

// reportGroupProblems says once, at startup, which group entries cannot be used
// and why. Those groups stay unanswered; everything else works.
func (b *Bot) reportGroupProblems(ctx context.Context) {
	problems := b.groups.ConfigProblems()
	if len(problems) == 0 {
		return
	}
	for _, p := range problems {
		b.log.Error("max: group entry cannot be used", "reason", p)
	}
	var sb strings.Builder
	sb.WriteString("Группы в конфиге не работают, исправьте - включатся сами.\n")
	for _, p := range problems {
		fmt.Fprintf(&sb, "- %s\n", p)
	}
	sb.WriteString("Всё остальное работает: личные переписки и правильно заполненные группы.")
	b.notifyAdmins(ctx, clipRunes(sb.String(), groupProblemRunes))
}

// Name satisfies gateway.Adapter.
func (b *Bot) Name() string { return "max" }

// apiBaseURL is the API root this bot talks to: CODDY_MAX_API_BASE when set,
// the v2 host otherwise.
func (b *Bot) apiBaseURL() string {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv(config.MaxAPIBaseEnv)), "/")
	if base == "" {
		return config.DefaultMaxAPIBase
	}
	return base
}

// Start connects to the MAX Bot API and runs the update loop until ctx is
// cancelled. The loop hands every update to the bot itself, which turns a
// message into a session turn and a callback into the answer of a waiting
// prompt.
func (b *Bot) Start(ctx context.Context) error {
	token := b.cfg.EffectiveToken()
	if token == "" {
		return fmt.Errorf("max: no bot token; set gateways.max.token or the %s environment variable", config.MaxBotTokenEnvVar)
	}
	b.log.Info("max: groups", "enabled", b.groups.Enabled())
	hc, err := proxyutil.BuildHTTPClient(b.cfg.Proxy)
	if err != nil {
		return fmt.Errorf("max: %w", err)
	}
	if b.cfg.CAFile != "" {
		if hc, err = withRootCA(hc, b.cfg.CAFile); err != nil {
			return fmt.Errorf("max: %w", err)
		}
	}
	// The poll client must have a deadline of its own. The one proxyutil builds
	// carries none - it either hands back http.DefaultClient or a bare
	// &http.Client{} - and a client without a Timeout waits for the operating
	// system to give up on a dead connection, which is minutes of silence for
	// a bot that should answer in seconds. WithHTTPClient replaces the safe
	// default NewClient sets, so the deadline is put back here, above the poll
	// timeout the server is allowed to hold the request open for.
	hc = withFiniteTimeout(hc, b.cfg.PollTimeout()+15*time.Second)
	b.httpClient = hc
	base := b.apiBaseURL()
	if base != config.DefaultMaxAPIBase {
		b.log.Info("max: api base override", "base", base)
	}
	client := NewClient(token, WithHTTPClient(hc), WithBaseURL(base),
		WithPollTimeout(b.cfg.PollTimeout()), WithCursor(b.cursorPath))

	me, err := client.Me(ctx)
	if err != nil {
		return fmt.Errorf("max: token check: %w", err)
	}
	b.selfID = me.UserID
	b.name = me.DisplayName()
	b.log.Info("max bot connected", "name", b.name, "user_id", b.selfID)

	// The hub starts this bot again after an error: workers of the previous
	// run ended with its context, and its permission prompts were withdrawn,
	// so both start afresh.
	b.mu.Lock()
	b.stopping = false
	b.workers = make(map[string]chan workerJob)
	b.mu.Unlock()
	b.setClient(client)
	defer b.setClient(nil)
	// Answers MAX refused while the platform was unreachable go out now, before
	// any new turn takes the poll loop: they are older than whatever comes next,
	// and the person they were written for has waited long enough.
	go b.flushOutbox(ctx)
	// Group entries that cannot be used are named once, after the client exists:
	// the log carries them for whoever reads it, the admins get a letter for
	// whoever wrote the file. The gateway keeps running - one bad group must not
	// take the personal chats down, and returning an error here would have Coddy
	// restart this adapter every five seconds (external/gateway/hub.go).
	b.reportGroupProblems(ctx)

	// The client shows these when somebody types "/". Best effort: a bot that
	// cannot publish its hints still answers people, and the next Start tries
	// again.
	b.publishCommands(ctx)

	// Answers of turns no chat asked for - a background task finishing, a
	// scheduler job, another window - reach the chats that hold their
	// conversation (chatwatch.go). The watchers live as long as this Start.
	b.mu.Lock()
	b.watchCtx = ctx
	b.mu.Unlock()
	b.armWatchers(ctx)

	// Turns run under a context of their own, so that stopping the bot stops
	// intake first and generation second: a token rotation must not cut an
	// answer off half-written.
	turnCtx, cancelTurns := context.WithCancel(context.WithoutCancel(ctx))
	defer cancelTurns()
	b.mu.Lock()
	b.turnCtx = turnCtx
	b.mu.Unlock()

	err = b.PollLoop(ctx, client, b)

	// What is still held here is already past the cursor: a burst waiting for
	// its clock when the loop ends would be lost with the process, so it goes
	// out now, and the drain below waits for its turn.
	b.bursts().flushAll()

	b.mu.Lock()
	b.stopping = true
	b.mu.Unlock()
	b.drain()
	if ctx.Err() != nil {
		return nil
	}
	return err
}

// setClient records the client of a running bot; nil means the bot stopped.
func (b *Bot) setClient(c *Client) {
	b.mu.Lock()
	b.client = c
	b.mu.Unlock()
}

// connectedClient is the client of a running bot, nil when stopped.
func (b *Bot) connectedClient() *Client {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.client
}

// bursts is the buffer of open message bursts, built on first use (burst.go).
func (b *Bot) bursts() *burstBuffer {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.burst == nil {
		b.burst = newBurstBuffer(b.burstWindow, b.deliver)
	}
	return b.burst
}

// turnContext is the context turns run under: the start's context without its
// cancellation, so a stop ends intake before it ends generation.
func (b *Bot) turnContext(ctx context.Context) context.Context {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.turnCtx != nil {
		return b.turnCtx
	}
	return ctx
}

// watchContext is the context the conversation watchers live in (chatwatch.go).
// A bot that never started - a test, mostly - has none, and a background
// context is the fair stand-in there.
func (b *Bot) watchContext() context.Context {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.watchCtx != nil {
		return b.watchCtx
	}

	return context.Background()
}

// drainTimeout bounds the wait for turns still running when the bot stops.
const drainTimeout = 20 * time.Second

func (b *Bot) drain() {
	done := make(chan struct{})
	go func() {
		b.inFlight.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(drainTimeout):
		b.log.Warn("max: turns still running at stop", "waited", drainTimeout)
	}
}

// withRootCA returns a client that trusts the certificates of the PEM bundle
// at path in addition to the system store - a national root is an addition to
// it, not a replacement. The client given is copied, never modified in place:
// BuildHTTPClient answers "inherit" with http.DefaultClient itself, and a
// gateway setting must not reach every other request of the process.
func withRootCA(hc *http.Client, path string) (*http.Client, error) {
	pem, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("ca_file: %w", err)
	}
	pool, err := x509.SystemCertPool()
	if err != nil || pool == nil {
		pool = x509.NewCertPool()
	}
	if !pool.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("ca_file %q contains no certificate", path)
	}
	tr, ok := hc.Transport.(*http.Transport)
	if !ok || tr == nil {
		base, ok := http.DefaultTransport.(*http.Transport)
		if !ok {
			return nil, fmt.Errorf("default transport is not *http.Transport")
		}
		tr = base
	}
	tr = tr.Clone()
	cfg := tr.TLSClientConfig
	if cfg == nil {
		cfg = &tls.Config{MinVersion: tls.VersionTLS12}
	} else {
		cfg = cfg.Clone()
	}
	cfg.RootCAs = pool
	tr.TLSClientConfig = cfg
	out := *hc
	out.Transport = tr

	return &out, nil
}

// withFiniteTimeout returns a client that gives up on a dead connection of its
// own accord. The client is copied, never changed in place: proxyutil may hand
// back http.DefaultClient, and a deadline written into that one would reach
// every other part of the program. A deadline the caller already set is kept
// when it is shorter than the one asked for here.
func withFiniteTimeout(hc *http.Client, atLeast time.Duration) *http.Client {
	if hc == nil || atLeast <= 0 {
		return hc
	}
	if hc.Timeout > 0 && hc.Timeout <= atLeast {
		return hc
	}
	out := *hc
	out.Timeout = atLeast

	return &out
}
