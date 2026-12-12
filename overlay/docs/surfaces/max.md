# MAX gateway

Coddy can answer in [MAX](https://max.ru/) (МАКС), the Russian messenger, as a bot. A person writes to the bot in a direct chat or mentions it in a group, and the message starts or continues an agent turn; the answer streams into one message of the chat. The bot runs inside `coddy serve` next to the HTTP server and the Telegram bot, and every conversation is an ordinary Coddy session, so the web UI shows it live.

Like the [Pachca gateway](pachca.md), the adapter is deliberately smaller than the [Telegram gateway](gateway.md): it reads the bot's `GET /updates` stream by long polling instead of receiving a webhook, so the machine running Coddy needs no public address. It covers chat turns, a few commands, buttons for subagent permission prompts, and per-chat access and isolation.

## Contents

- [Set up the bot in MAX](#set-up-the-bot-in-max)
- [Configuration](#configuration)
- [Running it](#running-it)
- [How the bot behaves](#how-the-bot-behaves)
- [Commands](#commands)
- [What somebody who is not an admin may do](#what-somebody-who-is-not-an-admin-may-do)
- [Answers, limits and formatting](#answers-limits-and-formatting)
- [Incoming files pile up](#incoming-files-pile-up)
- [Permissions](#permissions)
- [What is not supported](#what-is-not-supported)
- [Troubleshooting](#troubleshooting)

## Set up the bot in MAX

1. Create a bot in MAX and copy its API token. The adapter sends the token raw in the `Authorization` header of every request, exactly as the MAX Bot API expects.
2. Point `ca_file` at the MinCifry root certificate bundle. MAX serves its API over a certificate signed by the Russian national root, which is not in the system trust store of most hosts; without `ca_file` the client fails with `x509: certificate signed by unknown authority`. The bundle is added to the system store, never a replacement for it.
3. Put your MAX user id in `admins`, otherwise the bot lets nobody in but approves nothing for anybody, and `--dry-run` warns about it.

The bot token is a secret: leave `token` empty and export `MAX_BOT_TOKEN` (for example in `~/.coddy/.env`) to keep it out of `config.yaml`.

## Configuration

```yaml
gateways:
  max:
    enable: true
    token: ""                    # or MAX_BOT_TOKEN in the environment or ~/.coddy/.env
    proxy: ""                    # inherit (default), none, or an http(s)/socks5(h) proxy URL
    ca_file: ""                  # PEM bundle of the MinCifry root (required in practice)
    poll_interval_seconds: 1     # 1 to 60; pause between two polls
    poll_timeout_seconds: 30     # 1 to 60; how long one poll may be held open
    admins: [12345]              # MAX user ids
    default_access: all          # all | admins | group:<name>
    default_isolation: individual  # individual | shared | admin
    user_groups:
      - name: devs
        user_ids: [12345, 67890]
    chats:
      - chat_id: 334
        isolation: shared
        access: group:devs
```

Access and isolation read exactly like the Telegram ones ([Access levels](gateway.md#access-levels), [Session isolation modes](gateway.md#session-isolation-modes)): `default_access` decides who may talk to the bot, `default_isolation` whether a group chat has one session per person, one for everyone, or one for the admins only, and `chats[]` overrides both per chat. A direct chat (a `dialog` in MAX) always has a session of its own.

**The agent knows who writes to it.** Every turn carries one more line in the surface prompt: the card's name, the MAX identifier, whether that person is the bot's admin, the kind of chat and its `chat id`. These come from the platform with the message and cannot be forged in its text. The gateway always held access decisions on them while the model saw none, so it could not tell an admin from a stranger who found the bot. The same line carries the rule: personal facts about a person and their family are discussed in the bot admin's chats only, and elsewhere the answer is that this is private and the bot's owner must be asked.

**The agent reads what the person answers.** A message written as a reply arrives with the quoted message inside it — identifier, sequence and text — so the same surface prompt says which message is being answered, with the quotation cut at 400 runes. Until 01.12.2026 the adapter's message structure named no link at all: the quotation was dropped on the way in, and an answer to a message written a week earlier arrived as a sentence out of nowhere while the person saw the quotation in their own client and had every reason to think the bot saw it too. The quotation rides in the prompt and never in the message text, so the person's own words stay exactly as written.

**A quoted picture is a picture, not a silence.** Text was the whole story until 05.12.2026. A reply to a photograph carries no text at all — only the picture inside the quotation, under `link.message.attachments` — and that field was not named either, so the agent was told nothing and answered a sentence with no question behind it while the person's client showed the quoted photograph. The attachment is now read from the same place the text is, fetched into the conversation's `Max-in/Media`, and handed to the model as a part of the turn with its own heading in the prompt, so a quoted picture is never taken for a new one. If the fetch fails the note says so plainly instead of promising a picture the agent does not hold: an admission costs one sentence, a false promise costs the answer.

The same keys are on the **Gateways** tab of the web settings, and a token or any other key changed there rebuilds the MAX bot in place, leaving a Telegram bot in the same process running. The field reference is in [config.md](../reference/config.md).

## Running it

The adapter is behind the `gateway` build tag (or `gateway.max` for this adapter alone); the release binaries, the packages and the Docker image carry it.

```bash
make build TAGS="gateway.max"
```

```bash
coddy serve --dry-run
```

`--dry-run` checks the token with `GET /me`: an error for a missing or revoked token, a warning when `admins` is empty. Then start the server:

```bash
coddy serve
```

The banner names the bot (`gateway     max`), and the log says `max bot connected` with its name and user id. `CODDY_MAX_API_BASE` points the bot and the dry run at another API base, a test server for example; the default is the MAX Bot API host.

## How the bot behaves

- **Direct chat**: every message is for the bot.
- **Group chat or channel**: the bot answers a message from anyone the access level lets in. Mention gating (answering only a message that names the bot) is not implemented yet, so a group the bot is added to should keep `default_access` to `admins` or a named group.
- **Order and catch-up**: the bot long-polls `GET /updates` every `poll_interval_seconds`. The cursor moves only after a whole page is handled, so a stop in the middle of a page replays it on the next start instead of losing the rest; a message id is de-duplicated so a replayed page still runs one turn. The position is kept in `<sessions>/gateway_max_cursor`, so a restart answers what was written while the bot was down.
- **One turn at a time per session**: messages of one conversation queue up behind the running turn, and a stop or a restart waits up to 20 seconds for the running turn and the queued ones before the bot goes. A message that finds the queue full (32 waiting) is not taken, and the chat is told to send it again.
- **The bot never answers itself**: its own messages arrive back in the stream and are told apart by the `is_bot` flag of their sender.
- The chat-to-session map lives in `<sessions>/gateway_max_sessions.json`, apart from the Telegram and Pachca ones.

## Commands

| Command | What it does |
|---------|--------------|
| `/help`, `/start` | The command list and a greeting. |
| `/clear` | Starts a new session for the conversation; the old one stays on disk. |
| `/resume` | Lists the sessions of this server - eight per page, the one the chat is on marked ▶️ - and switches the conversation to the one a tap names; `/resume <id or part of a title>` finds it by id prefix or by a fragment of the title, and a single match switches at once. The origin is a pictogram: ✈️ Telegram, 🌐 web or console, 💬 another gateway, nothing for MAX itself, and `/help` carries the legend. The session is loaded before the chat is bound to it, so a bundle that cannot be read leaves the chat where it was. Admins only, as on the Telegram side. |
| `/stop` | Ends the turn running in this conversation at once, through the same session cancel the web UI and the CLI use (`session/cancel`, so the session knows a person stopped it and the core ends the turn quietly instead of reporting an interrupted generation) - the model's work is cancelled, not merely hidden - and drops whatever waits behind it in the queue, since a waiting message would start a new turn the moment the stopped one returns. It is answered on intake, before the burst wait and before the queue, so it never waits for the answer it stops. In a group this is the admins'. |
| `/model` | Opens an inline menu with one row per configured model; the current model is marked with ✓. A tap switches the model for the conversation and moves the checkmark to the new choice. `/model <id>` still sets the model directly by text. The menu is offered to admins in every chat, a personal one included; a non-admin tap is answered with *Менять настройки в этом чате могут только админы бота.* An admin's pick is also remembered as the bot's last model, so the next new conversation of the bot starts on it; anybody else's pick stays in their own session. |
| `/context` | The context window usage of the conversation's session. A conversation that came back by `/resume` holds history but no measurement yet - the breakdown is taken at the end of a turn - so the answer names how many messages are in it instead of claiming it is empty. |
| `/goal <objective>`, `/goal`, `/goal pause`, `/goal resume`, `/goal clear` | The session goal, handed to the session like on every surface ([Session goal and supervisor](../features/session-supervisor.md)). |
| `/agent`, `/plan`, `/ask`, `/think`, `/nothink`, `/reasoning <level>` | Settings commands, handed to the session; `--once` and `--count=N` limit them to the next messages. |

Every command is read in any case: `/stop`, `/STOP` and `/Stop` are one and the same, and so are the rest - the word is lowercased when the text is parsed.

A switch of the conversation is invisible in a messenger: the messages stay where they are and the session behind them becomes another one. So `/resume` posts a **history card** right after the confirmation - a divider with the conversation's title and how many messages it holds, then up to thirty of its last messages, newest first, one per line: a `DD.MM.YY-hh:mm:ss` stamp in the machine's own zone, then `👤` for the person or `🤖` for the agent, then the text shortened to 120 characters - and a **📜 Развернуть** button that pages the whole transcript the way the details button pages a tool output. The transcript is read from the session, not from the chat: MAX stores what it rendered, without the markdown markers. Markers a messenger does not render are dropped before posting as well: a heading `##` and a code span in backticks reached the reader as characters (25.11.2026), so the card and the transcript carry the words without them, while single underscores are left alone - `L_POOLS` is a name, not an italic phrase. A card has to fit one message, and its length is counted in the same units as the platform's limit - UTF-16 code units, where the `👤` and `🤖` markers cost two: counting
characters produced a card that passed our own check and hit the platform's
(`Field 'text' size (4014) must be at most 4000`), and the person saw the confirmation with no history under it.
A long conversation therefore loses its oldest lines and gets the "…и ещё N строк" note, and if the platform
refuses the message itself, a line saying so goes to the chat: a promise does not disappear in silence. Nothing is deleted on a switch - in a dialog the bot may remove only its own messages, and a screen half-wiped reads worse than a full one.

When the conversation switched to is busy with a turn of another window - the web interface, the desktop window or the console - the switch card says so plainly: *Ответ появится здесь, как только ход закончится: он идёт в другом окне.* The gateway mirrors only the turns it started itself: that is decided when a turn begins, and a turn of another surface cannot be joined afterwards. So the answer is taken from the conversation itself: every conversation some chat is bound to is read again every two seconds, and whatever appeared in it without this gateway's doing goes to the chat - a turn of another window, a wake after a background task, a scheduler run. The watcher lives as long as the gateway rather than until the end of one turn: an answer written an hour after a wake would otherwise stay inside the conversation again and reach nobody. The address is resolved at the moment of delivery: the binding store is asked for every chat holding the conversation right now, and each of them gets the answer; if `/resume` moved the chat while the turn ran, the old chat gets nothing. A refusal from the platform does not lose the answer - it is parked in the queue and leaves on the next connection. A conversation no chat holds is not sent anywhere: the answer waits in the web interface, and the log carries a line saying there was nowhere to deliver it. Tool cards never go to the chat: they stay in the window the turn runs in, and an answer this gateway delivered itself is not taken from the conversation a second time. What was written before a watcher existed is never replayed: after a restart the conversation is not loaded yet, and "nothing yet" must not be read as "an empty conversation", or the whole history would arrive in the chat at once. The reverse holds too: the watcher never repeats the text of this gateway's own turn. The transcript keeps a turn as one block although the chat received it line by line, so the end of a turn records how far the conversation has been delivered, and the watcher leaves everything up to that mark alone. While a turn runs the chat shows "typing…" in its header, and not only for a turn started in MAX: a turn from the browser, the desktop window, the console or a wake after a background task shows it too. The hint is renewed for as long as the turn takes and dies with the answer, because silence from the question to the first word reads as a fault. The action travels to a chat id, while a private conversation's key carries the person, so the id is taken from an inbound message; a conversation nobody has written in since the start shows no hint at all - guessing a chat id is worse than showing none. A scheduled job reports into the administrator's own chat under a `⏰ Задание:` header, and a run whose whole answer is `без изменений` is not posted at all: that text stays in the job's own session, so a routine "nothing happened" line never crowds the conversation and a real failure is not read past among such lines. The phrase is compared whole and never as a prefix - `без изменений, но MOEX не ответил` carries news and is shown.

What changes the settings - the settings commands, `/model` and `/clear` - is the admins' (`admins`) in every chat: anybody else is answered *Менять настройки в этом чате могут только админы бота.* `/resume` is the admins' in every chat as well, but it answers in its own words - *Показывать и переключать беседы могут только админы бота.* - because it changes no setting: the list holds every conversation the bot has, and a chat bound to somebody else's session shows their history from the next turn on. The modes and the reasoning level stay available to everybody where the chat is not shared; in a group they are the admins' too, and a direct chat has no members to share anything with. Anything else that starts with a slash is not a command: in a person's message it is ordinary text and goes to the agent as written - that is how a question quoting a line that begins with a slash still arrives (the invisible characters a client puts behind a quoted slash are dropped before the message is read, or the command name came out spoiled and the whole message vanished). A bot sender is never answered at all.

The client offers these when somebody types `/`: at every start the bot publishes its list through `PATCH /me/commands` (at most 32 commands, a name up to 64 characters, a description up to 128; an empty list takes the hints away). The descriptions are in Russian, because MAX is a Russian product and the person reads them there, while the command names stay in Latin since they are what gets typed. The published list is all eleven commands - `start`, `help`, `model`, `stop`, `agent`, `plan`, `ask`, `context`, `goal`, `resume`, `clear`: MAX keeps one list per bot and shows the same one in a group. Showing all of them is the operator's decision of 13.11 - a person should see what the bot can do, and a command they may not run simply answers that it is for admins. Which ones those are, `helpText` says: it splits the list into what is for everyone and what is for the bot's admins. The catalogue works too but never appears in the hints: `think`, `nothink`, `reasoning` and `toolset` work and are handed to the session, but stay out of the hints, as the aliases `effort` and `no_think` do. A refused publish is a warning in the log, not a failure: the bot answers without hints and publishes again at the next start.

## What somebody who is not an admin may do

The bot sees who wrote every message. Its admins (`admins`) can do everything; anybody else gets the conversation and nothing that changes the agent: only reading inside the session's working directory, the documentation, a web search, the plan and a question back; everything else - MCP tools included - is refused, and every call that needs approval is refused, whatever the session's permission mode and its grants - the same rule as the Telegram bot. With an empty `admins` list everybody only chats, and `--dry-run` warns ([What somebody who is not an admin may do](gateway.md#what-somebody-who-is-not-an-admin-may-do)). MAX has no web UI entry: the chat is the whole surface.

## Answers, limits and formatting

A message that arrives while the session's previous turn is still running waits for its place: the turns
of one session are serialized, and the message is taken as soon as the turn ends. It is never thrown
away for being early: the wait lasts as long as the other turn does - up to half an hour - and after a
couple of seconds the chat gets the promise that the message was taken and will run by itself. A session
standing on a question says so in that promise, because then the person is the one being waited for.
Only when half an hour runs out the chat is told, in Russian, that the message was not run at all; the
internal "session busy" text never reaches the person.

The gateway is transparent both ways. A message typed in MAX runs in the session the chat is bound to, and a turn somebody starts on another surface - the browser, the console - is published into that chat as well, with the person's own line shown there first: an answer without the question it replies to reads as a monologue. A turn this chat started is left alone, so nothing is shown twice. A question with options and a permission prompt go to both surfaces at once: the first answer decides, and the other prompt is withdrawn with the note «✅ Ответ дан в другом окне.», so a keyboard nobody can use any more does not hang there. A permission request answers itself only when the mode it was asked under is «no questions»: the mode of the agent that asks, or, when it names none, the mode of the session the turn runs in. A forced prompt - a hook's ask, a command the safety check did not clear - is asked in every mode, and a request that carries neither stamp is a question too, even though it looks like one the session has already settled: an answer given to nobody is an approval nobody gave, and the surface that asked keeps waiting for a press that will never come. Every request leaves its stamps in the log, so a card that appears in a mode that asks nothing is explained without reading the core.

A question card also carries the button «✍️ Свой ответ» - the same thing the browser's free-answer field is. Pressed, the card is rewritten: the buttons come off, «✍️ Свой ответ: напишите его следующим сообщением.» appears at the bottom, and the next message of this chat becomes the answer to the question. Once only: the message after that is an ordinary turn again. A command is never an answer - it runs as a command and the wait ends. The wait lasts exactly as long as the question: the turn ends, the card goes with «Больше не жду.». A message that carries no text, a picture or a file, is not the answer either: the card says the same thing again and waits for text.

A question the page asked before the chat was attached is not lost on the chat: switching into such a
conversation asks the same question here, and the answer from either surface ends the wait for both -
the card of the other one closes with «✅ Ответ дан в другом окне.» The question comes after the
switch card, never before it, and a switch into a conversation that stands still on a question says
«в беседе ждёт ответа вопрос — карточка ниже» instead of calling that work.

A permission prompt raised before the chat was attached is asked here the same way: the card «Беседа
ждёт разрешения» lists the options of that very prompt, an answer from either surface frees the turn,
and the card of the other one closes. Without it the turn would stand still on an approval the person
cannot see, and only the window that raised it could let it go.

A line and the picture it is about are two messages of MAX, a second or two apart, and the bot holds both for a moment - three seconds, restarted with every new message of the chat - so they run as one turn: the answer covers the text and the picture together, instead of answering the text and then taking the picture as a separate question. A command never waits: it is answered at once, and whatever the chat held before it goes first, so the order of what was written stays the order of what is answered. The wait only delays the start of the turn; what is held has already passed the polling cursor, so a stop hands it over instead of losing it.

One line of a turn can reach a chat by more than one road - the turn's own sender and the chat mirror that follows the session - and both end in the same call to the platform. The gateway remembers what it posted for the last three seconds and does not send a second copy of the same line into the same chat: an answer the person reads once is written once, and the dropped copy is named in the journal (`max: duplicate line dropped`).

Two roads can also take the same *answer* twice, and that is what the watcher must never do. A turn started on another surface - the browser, the console - delivers its answer itself through the chat mirror and only then records where the watcher has to start: the transcript keeps a turn as one block, so bytes never match and the mark is the only fact to go by. The mark is written before the chat is released, and for three seconds after a turn of that conversation stopped running the watcher posts nothing there and leaves its pointer alone, looking at the same block again once the window is over. On 22 November a tick fell between the running flag clearing and the mark, and the chat read the same answer twice, half a second apart, while my own runs of the same build never hit it: a float is closed by construction, not by hoping the ticks fall elsewhere. When an answer does go out moments after a turn ended, the journal says so (`max: the answer arrived moments after a turn of this conversation ended`), so a repeat names itself instead of waiting to be found in a screenshot.

An answer the platform refuses is no longer lost. On 19 November the platform went quiet for fifteen seconds: the answer was written in thirteen, posted once, took a timeout and died with the connection, while the chat showed silence and the person had to ask whether an answer existed at all. The text is now attempted four times, with pauses of two, four and eight seconds, and only for a refusal that may not happen again - the network, a server error, a rate limit. A refusal that will stand - a bad token, a chat that no longer exists - comes back at once, because waiting twice for the same refusal helps nobody. If the attempts run out the answer is parked in a queue in the state directory next to the chat map and the poll marker, and goes out when the bot is next connected: a network blip costs a delay instead of the answer. The queue holds fifty answers at most, and one older than a day is dropped - a reply found a day later answers nothing.

The size a message is cut at is the size MAX counts, not the size we write. `Client.Send` puts a zero-width space after every dot of a host-like word so the platform stops drawing preview cards, and each of those is one more unit. Measuring the raw text therefore let a piece of 3 967 units arrive as 4 009 and be refused: on 22 November such an answer was parked, refused again at every restart and could never leave. A technical answer names files, so the difference is not a rounding error. The count is now taken on what actually leaves the machine, and a parked answer is cut the same way a live one is cut, so the queue can never hold a message that no attempt will ever be able to send.

The answer is posted as one message at its first words and edited in place while it is written, with the running tool's name under it; at the end the message is replaced by the full answer. An answer longer than 4000 runes is split into further messages without cutting a rune. The sender keeps to about two writes a second, so the answer is delivered in chunks rather than refused.

Pictures the agent reads during a turn are posted into the chat as the calls happen, not with the answer: each one is a message of its own, captioned with the file's name.

Everything a person sends is saved, not described. Each attachment of an incoming message lands in the conversation's own `Max-in` folder inside its working directory - documents in `Max-in/Docs`, pictures, recordings and videos in `Max-in/Media` - and the prompt of the turn names every saved file with its size, its duration, its full path and, when the platform transcribed a recording, that text too. The gateway does not open a video or a recording: what to do with them is the agent's business, and it decides with the tools it has. A name is kept as sent when the platform gave one and the operating system accepts it; separators, traversal and the characters Windows refuses are repaired, a name the system keeps for a device is pushed aside, and a name already taken gets a number instead of replacing the file. The limits are the platform's own, so a file MAX accepted is never refused here: 250 MB for a video, 256 MB for a recording, 4 GB for a document, 50 MB for a picture. A video's payload is a player page, not the file, so the bytes come from `GET /videos/{token}`, best resolution first. A length is read, not trusted: the platform reports it in milliseconds in the attachment and in microseconds in the video details answer, so the number is tried both ways and as plain seconds, and the reading that agrees with the file's own size wins - a video is believed between 40 kbit/s and 16 Mbit/s, a recording between 8 and 800 kbit/s. A length no reading fits is left out instead of being shown as "183 min 20 s" for an 11-second clip. A file that could not be fetched, or that the platform would not hand over, is named in the chat with the reason, and the turn goes on.

A document the agent produces reaches the chat the same way, as a message of its own: a call that captured a workspace file as an artefact publishes it in the call's meta, and the gateway sends it when the call completes. MAX takes it in three calls - `POST /uploads?type=file` answers an address, the bytes go there as multipart in a field named `data` with no authorization, and `POST /messages` carries the token that the second answer returned; the first answer carries none. One message carries one document, captioned with its name and, when whoever produced it wrote anything about it, that text after it, cut at the same budget of 4000 units of the form that is sent, not runes: 4000 emoji are 8000 units, and the platform refuses the message that carries the file. Nine document kinds go out - pdf, doc, docx, xls, xlsx, csv, txt, zip, md - up to 25 MiB, which is the ceiling Coddy puts on a file a tool call captures as an artefact (100 MiB for a whole session); the platform itself takes 4 GB, but a turn lasts ten minutes and the upload inside it five, so the smaller of the two is the one that decides, and the refusal names the limit it hit. A video and a recording go out as ordinary files: the upload and the message are the ones a document takes, and the chat gets a file it keeps and can save. That is deliberate - the video upload answers XML rather than JSON and issues its token together with the address, while the file upload is a plain answer whose token never failed - and the price is the player the chat would have offered. Their kinds are still told apart, because they are bigger and the platform prepares them after the upload: mp4, m4v, f4v, mov, mkv, webm and avi up to 250 MB, mp3, wav, m4a, ogg, aac, flac and opus up to 256 MB, with the longer wait they need - eight minutes on the wire, and the readiness repeat at five, ten, fifteen and twenty seconds, five attempts at most. The send list follows what the gateway takes in, so a file a person sent can always be returned: f4v and m4v are the same MP4 container under another name. Anything else is refused before a byte is uploaded, in Russian, in the chat. The bytes are the copy the session captured, checked against its digest and, for a chat that is not the admin's, against that session's own working directory, so a path the model wrote is never opened. `attachment.not.ready` - the platform still processing the upload - is waited out by repeating the message only, three, six and nine seconds apart, four attempts at most, because a repeated upload would leave a second copy nobody can delete. The picture is uploaded to `POST /uploads?type=image` and sent as an image attachment, and it is the copy the session kept of what the model was shown - not the workspace file, which may have changed since. A picture MAX refuses, or one that cannot be read, is left out, and the answer still comes.

The road a file takes and the road a tool card takes were put through an independent review on 06.12.2026 - three reviewers of three model families, every finding checked against the code - and six things it found are fixed here. A document that did not go is now named in the chat: «⚠️ Файл «отчёт.pdf» не ушёл: мессенджер отказал. Текст ответа выше.» - until then only the journal knew, and the person saw an answer whose file never came. A turn started in a browser tab, the console or a background task can now send the file it produced, because the sender such a turn writes through holds the conversation's session for documents as well as for pictures; before, `sendFiles` found no session, wrote a warning and dropped the file. A caption and an opened call are counted in the units of the form that is sent, so a long command and a full page of output, or a caption written in emoji, no longer arrive as a message the platform refuses. A `/stop` in an idle chat leaves no mark behind: the next real failure of the agent still speaks instead of being taken for the person's own stop. The file of parked answers says out loud when it cannot be read, written or put in place, where before it lost answers in silence.

A tool call is a message of its own: the command it ran, with a 🔍 Подробности button under it. The button edits that same message into the command and what it returned, page by page when the output is long, and Свернуть puts it back to one line. The call is named by what it ran, not by the tool that ran it: the agent reports a call's arguments together with the call, so the message heads with the command - one line, cut at 220 runes - and the opened view prints the command in full above the output, as the web does. A short command is not repeated: when it already fits the title, the opened view goes straight to the output.

**One card per call.** The platform reports one call twice - that it started, and what it was made with - and every report used to post a card of its own: each command arrived in the chat as two cards, «⚙️ browser» above «⚙️ <command>» (02.12.2026). A call is now remembered by its identifier: the first report posts the card and the second rewrites it in place. A repeated call inside one turn adds no card at all - the card stays single and gains a counter when the turn ends: «⚙️ browser · ещё 7 раз». A folded card is named by its first command and lists the others in the counter line, up to three: «⚙️ cd … · ещё 2 раза: grep …; tail …». A count without the names would hide what actually ran. A turn may post at most twelve cards; the rest are counted and named in one line, «⚙️ Ещё N шагов не показываю: за один ход их было слишком много». This is the answer to a tool stuck in a loop: eight identical cards in a row read as a fault and cannot be untangled. Every card that does go out leaves a journal line, `max: tool call posted`, and a fold leaves `max: a repeated tool card is folded`: a wall of cards over an empty log explains nothing, and that is exactly what cost an hour on 02.12.2026.

The count and the list of names live in the stored call, not in the message: an opened card is rebuilt on every press, and a count written only into the message disappeared at the first «Подробности» - which is what happened on 02.12.2026 at 19:12. So «ещё N раз» shows both in the folded line and in the opened page, as its own line «🔁 ещё 2 раза: uptime; df -h». The guard against the double road of one turn recognises a call by its identifier too, not by the card's text: by text it took three different commands sent 12 milliseconds apart for copies of one call and dropped them, so the count never appeared at all.


A group gets no cards. The people in a group are not the people the machine was handed to, and a card carries the command, the paths in it and whatever the command returned, so in a chat whose id is negative the tool calls are not posted at all and only the closing answer arrives. A call that did not run is the exception: the group hears one line without the command and without the paths, because a silent failure is worse than an ugly one. A direct chat is unchanged. An admin can give the cards back to one chat with `tools: show` in its `chats` entry; the reverse works too - `tools: hide` in a direct chat.

**A step is a message of its own, and the answer is another.** Until 12.12.2026 the whole text of a turn went out as one answer, so what the model said before a tool call («проверю, есть ли dot», «нет прав sudo, попробую иначе», «готово, отправляю») was glued to the closing answer. The browser shows those steps as separate lines; in MAX they could not be told apart from the answer. Now every piece of text closed by a tool call goes out at once as its own line, and the last piece is the answer; the journal names it `max: a step of the turn posted apart`. The deltas of one message still arrive as one line: the stream is cut by calls, not by every delta.

A group gets no steps at all, as it gets no cards: a step names what the machine is doing and along which paths, which is exactly what the cards are kept out of a group for. When a turn says its piece before the last call and nothing after it, the group still hears that last piece as the answer - a silence instead of an answer is worse than a short «готово». A turn without tool calls is unchanged: one message, as before.

The call itself is kept by the bot, not in the message: a press after the turn has ended still finds it, and the store holds the last 200 calls.

MAX attaches a link preview to any word that reads like a host name, and a tool call is full of them: `README.md` is a domain - `readme.md`, a parked one that serves ad spam - and `burst.go` was read as one too, so the chat filled with cards for pages nobody sent. Every message and every edit therefore goes out with the query parameter `disable_link_preview=true`, which is the switch the reference documents on `POST /messages` and the only thing that works: the same name in the request body is dropped without a word, and neither `format` nor a code span changes anything. The API honours it on `PUT /messages` as well, although the reference does not list it there - an edit without it put the card back. The flag stops the card, not the link: the client would still draw a file name as a hyperlinked address, which the operator caught in a history card on 18.10. So the guard stays as well - a zero-width space after the dot of a host-like word, invisible to a reader and enough to stop MAX reading it as a host. A link somebody wrote with `http://` or `https://` keeps its words and still opens.

The answer goes out with `format: markdown`, so MAX draws what the agent wrote: bold, italic, strikethrough, code and headings arrive as formatting rather than as markers. Our own texts - menus, notes and confirmations - go as plain text, because a session or model id in them holds underscores that markdown would read as emphasis.

## Incoming files pile up

Attachments are saved in the `Max-in` folder with no overall quota and no automatic cleanup. Watch the
free space on the disk, especially under `default_access: all` and when large documents or videos come
in. Do not give the bot to unvetted users without a separate assessment of that risk. A quota and
automatic cleanup rules are under development.

The folder belongs to the conversation and sits inside its working directory: documents in
`Max-in/Docs`, pictures, video and recordings in `Max-in/Media`. The only per-file limit is the
platform's - MAX takes a document up to 4 GB. If the working directory is a git repository the folder
shows up in `git status`, so keep it ignored.

## Groups

Whether the gateway works in groups at all is decided by the build. Without the `gateway.max.groups`
tag there is no group code in the binary, and the gateway works in direct chats only; `/help` says so:
"Группы: выключены в этой сборке". A configuration that describes a group cannot be honoured by such a build,
and the bot says so once at startup - in the log and in a letter to the admins - while the group itself
stays unanswered. The gateway keeps running: one mistyped group must not take the personal chats down.

With the tag, a group works only when it is listed in `gateways.max.chats` together with a path and an
access level:

```yaml
gateways:
  max:
    chats:
      - chat_id: -1000000000001
        workspace: /srv/max-groups/podborka   # an absolute path, required
        access: group:testers                  # admins, all or group:<name>, required
        isolation: individual                  # optional
```

A group the configuration does not name gets no answers at all: no reply, no incoming file saved, no
session. The reason goes to the log once per chat (`max: group not answered`), not once per message.

An entry that is incomplete - no path, a relative path, no access level - is reported once at startup,
in the log as an error and in a letter to the admins, and that group stays unanswered. The rest of the
gateway, personal chats included, keeps working.

Being added to a group is reported to the admins - every admin, each in their own chat - with the group
title, its `chat_id` and who invited the bot. Being removed is reported the same way; a change of the
bot's own permissions is logged only. Nothing appears in the group itself.

From 10.12.2026 the platform stops sending the `user` object in `bot_added` and `bot_removed` - the
details of whoever added or removed the bot. The letter still goes out and the group keeps working:
admission is decided by `chat_id`, the title comes from `chat.title`, and the line about the person
carries the reason instead of a name - *платформа не сообщает — с 10.12.2026 объект user в этом
событии не приходит*. A line that simply vanished would leave the reader guessing whether the bot
lost the name itself. The `bot_admin_permissions_changed` event travels the same road and still
writes nothing into the chat: it changes rights, not membership, and stays a line in the journal.

A group's turn works in that directory and cannot leave it: reading, writing, incoming files and
outgoing documents all stay inside. The path is resolved to its real self (symlinks followed), because
otherwise the confinement would speak of the name of a place rather than the place. The bot creates
nothing: a directory that is missing or disappears leaves the group unanswered, and the admins receive a
letter with the path and the reason once an hour; when the directory comes back, work continues by
itself, with no restart.

A group's session is created in that directory. If a group's directory changes, a new session begins and
the previous conversation stays in the web interface, unbroken.

The directory is a promise only where somebody made it: a group whose workspace is set, or a chat entry
of the config that names one. Everywhere else the gateway's own directory is only where a new
conversation starts, and a conversation keeps the directory it was created in - so a chat whose
directory is merely a default keeps whatever `/resume` opened, even when that conversation lives
somewhere else. Where the directory **is** promised, `/resume` to a conversation from another directory
does not replace it behind the person's back: the answer names both paths and leaves the choice - fix
the group's path, or open that conversation in a direct chat. Until 25.11.2026 the default was enforced
like a promise, and every switch to a conversation in another directory was quietly replaced by an
empty one about twenty seconds later; `/context` then truthfully reported nothing to show.

## Permissions

An admin's own agent is allowed what it asks, like in Telegram: the operator configured the bot deliberately; for anybody else nothing is approved (above). A subagent whose definition narrows what it may do is asked about in the chat with **Allow** and **Reject** buttons, and the click is answered back with `AnswerCallback` so the button does not hang. A background subagent's prompt and a woken turn (a background task the agent started with `notify_on_finish`) are not delivered to the chat yet.

## What is not supported

Webhook intake (the bot only long-polls `/updates`), `/mcp`, reactions and forms, replies and quoting, group mention gating, detached subagent permission prompts, woken turns. A person editing a message does not start a turn. A message with no text and no attachment is answered with a note that the bot reads text or pictures; pictures are only passed to models that declare `multimodal: true`. Transcribing a recording is not the gateway's job either: the platform's own transcription is quoted when it sends one, and anything else is left to the agent's tools.

## Troubleshooting

- **`--dry-run` fails with `x509: certificate signed by unknown authority`.** Set `ca_file` to the MinCifry root bundle; it is added to the system store, not a replacement for it.
- **The bot answers in a direct chat but not in a group.** Check that `default_access` or the chat's override lets the person in.
- **Messages are missed across a restart.** The cursor is kept in `<sessions>/gateway_max_cursor`; make sure the state directory is on disk the next run sees.
- **Debug output for this bot alone**: `logger.levels` with `component: gateway.max` and `level: debug`, or `--log-level "info,gateway.max=debug"`. Every ignored update is logged at debug with a reason.
