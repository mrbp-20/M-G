# Our overlay on upstream Coddy

This repository is a fork of [`coddy-project/coddy-agent`](https://github.com/coddy-project/coddy-agent): the default branch `main` carries our work as a rebase-able overlay on `upstream/main`, and the branch `upstream` keeps the untouched upstream tree for comparison.

This file exists for one moment only: **when an upstream update conflicts**. It answers "why do we touch this file, and what has to survive the conflict", so the resolution is a decision taken with the reason in view instead of a guess.

Keep it current: a file added to the overlay, or a reason that changed, belongs here in the same commit.

## The rule

Two rules make updates cheap, and both are older than this document:

1. **MAX-specific code lives in new files.** A new file cannot conflict — nobody upstream changes a file that does not exist there. Today 178 of our 236 files are new, and they are the whole adapter: `external/gateway/max/*` (including `groups.go` and `groups_stub.go`, the two bodies of the optional group support), `external/gateway/serve_max.go`, `external/gateway/serve_max_stub.go`, `external/httpserver/chat_mirror.go`, `internal/session/session_origin.go` (which reads where a session started without loading it) and its test, `features/gateway_max.feature`, `scripts/maxgw-update.sh`, `scripts/maxgw-update-all.sh` with its Windows twins `scripts/maxgw-update-all.ps1` and `.cmd` (the whole cycle: look for a new Coddy and a new layer, download, build, restart), the two CI workflows (`.github/workflows/tests-max.yaml` and `security-max.yaml`), and the documentation set: `ARCHITECTURE.md`, `ARCHITECTURE.ru.md`, `README.ru.md`, `docs/surfaces/max.md` with its Russian twin, the two handover briefs, `docs/MAX-OVERLAY.md` and `docs/max-dossier/*`.
The count is taken against the release we are pinned to (`1.4.91`), not against the tip of `upstream/main`. The two coincide only right after a move; measuring against the tip stops being honest the moment it carries commits Pavel has not released yet, which is how three unreleased ones once counted his work as our deletions (2 910 of them, none of them ours).

2. **A change to somebody else's file is a hook, not a rewrite.** Two lines of registration beat a restructured function: upstream keeps moving those functions, and every line we add there is a line we pay for at the next rebase.

When a change to a shared file turns out to be generic — useful to any gateway, not only to MAX — it belongs upstream as a pull request. A merged pull request removes the file from the overlay for good. That is also the road to Pavel taking the gateway itself.

## Three states, not one

The same file lives in three places at once, and every number below belongs to exactly one of them.
Mixing them is how a document starts lying without anyone editing a wrong digit.

| State | What it is | Where the number comes from |
|---|---|---|
| The maintainer repository | this fork, rebased onto `upstream/main`; the only place a change is made | `git diff --name-status upstream/main...HEAD -- . ':(exclude)ui'` |
| The published layer | `overlay/` plus the manifest, built **from** the maintainer repository and nothing else | `LAYER_FILES` / `LAYER_NEW` / `LAYER_MODIFIED` in `VERSION` |
| After applying | a Coddy tree with the layer on top, which is what a client compiles | `apply.sh --check` on that tree |

The two differ by the files the package leaves out on purpose: `.gitignore`, the two handover briefs
they hold the operator's identifiers, and the maintainer-only build script. Those never reach a client,
so they are counted in the first state and not in the second.

## Files we share with upstream

54 files: every MAX change that had to land inside a file upstream also owns, does. Overlap is not conflict:
the rebase onto 1.4.2 found the upstream side had changed 687 files between 1.3.80 and 1.4.2, 21 of them
ours too, and the layer rebased with a single conflict, in `README.md`, which the map below gives to us by
intent. The lesson stands: what matters is not how many files both sides touched, but whether the same lines meet.

The rebase onto 1.4.5 changed 210 upstream files between 1.4.2 and 1.4.5, 17 of them ours. Two things came
out of it, and the second is the interesting one:

- the same `README.md` conflict, resolved the same way — ours by intent;
- a **semantic** duplicate git could not see: upstream 1.4.5 gave `internal/serve.Runtime` its own
  `AddTurnMirror` with a set of mirrors (`mirrors`, `mirrorMu`, `mirrorSeq`), which is exactly the registry
  we had written for ourselves. Both compiled into one method name. Ours was removed and every reader
  (`chatMirrorList`, and through it `TurnToChats`, `SayToChats`, `SayJobReport`) now reads upstream's set.
  Textual conflicts announce themselves; a second copy of the same idea does not — `go build` found it.

The rebase onto 1.4.15 changed 237 upstream files between 1.4.5 and 1.4.15, 12 of them ours. It produced
exactly one conflict, the same `README.md`, resolved the same way — ours by intent. Nothing else had to be
touched: every hook stayed where it was, in `internal/agent/react.go`, `internal/config/jsondto.go`,
`internal/config/config.schema.json`, `external/httpserver/server.go` and the three config documents, and
`go build` with both tag sets, the whole test set and the config schema came out green on the first try.

The rebase onto 1.4.16 was the smaller one: 25 upstream files between 1.4.15 and 1.4.16, two of them ours
(`AGENTS.md` and `internal/agent/react.go`), and git merged both without a conflict — the hook lifecycle
Pavel added landed next to our artefact metadata in the same file. The package takes its base hashes from
the commit this branch sits on, so 1.4.16 is the only tree the layer accepts and 1.4.15 is refused until
somebody rebases; that is the whole point of the manifest's base column.

The rebase onto 1.4.34 was the largest so far: eighteen releases, 519 upstream files between 1.4.16 and
1.4.34, +35 416/−1 652, and 23 of them ours. Replaying 216 commits produced six conflicts, and only one of
them was the usual document seam.

| File | What met there | How it was settled |
|---|---|---|
| `README.md` | our layer map against Pavel's rewritten README | ours, as every time: the map is ours by intent |
| `external/httpserver/server.go` | Pavel now declares `promptOpts` above the profile turn, with statistics and image generation; our commit declared its own copy below | our duplicate line dropped, the two chat-mirror calls kept inside Pavel's turn |
| `external/httpserver/bridge.go` | the question wait's channel now carries a `questionReply{result, err}` instead of `*acp.QuestionResult`; our commit added the branch that asks the chats too | one loop: Pavel's reply shape, our `fromChat` branch beside it |
| `external/httpserver/questionhub.go` | the same channel change, plus our `questionParams` map, `init()` and the two answer helpers | Pavel's map type kept, our map and helpers added, the chat's answer sent as `questionReply{result: ...}` |
| `internal/serve/runtime.go` | Pavel introduced his own `AddTurnMirror` — a set of surfaces mirroring a turn between windows — under the name ours already used for the chats | ours renamed `AddChatMirror`; `serve_max.go` and the `max/mirror.go` comment follow the new name, while the three `cmd/coddy` call sites stay on Pavel's method, which is what they always wanted |
| `external/httpserver/bridge.go` (again) | an old commit of ours registered the permission wait a second time, below the line Pavel now has | the duplicate dropped, only `rememberPermission` kept |

Two more things the rebase itself could not catch, found by the gates rather than by git: our
`external/gateway/max/sender_blocks_test.go` had lost its build tag, so `go vet` without the gateway tags
reported `undefined: newSendServer`; and our `questionhub_test.go` still read `.Answers` off the channel,
which the new reply type does not have. Both were ours, both fixed in place. After that `gofmt` is silent,
`go vet` is clean with no tags, with `gateway.max` and with the full set, all three builds pass, and the
tests are green: gateway 98.6 s under `-race`, `external/httpserver` 74.6 s, `internal/agent` 86.4 s,
`internal/session` 68.1 s, `internal/serve` 2.3 s, `internal/config` 1.6 s.

The rebase onto 1.4.39 came a day later and was the quietest of the four: five releases (1.4.35 ... 1.4.39),
190 upstream files, +10 343/-2 728, and fifteen of them ours. Git needed no help at all - replaying 234
commits produced **no conflict**, which `git merge-tree` had predicted before the rebase began. The
frightening one, #770 "scope design and project instructions by surface", turned out to touch neither
`external/httpserver` nor `internal/session`: it rewrote the rules, cut `DESIGN.md` down by 1 839 lines and
grew `specs/` and `internal/docsgen`. Every hook stayed where it was - `SurfaceSystemPrompt`,
`mirrorToChats` and `sayToChats` in `server.go`, `ChatMirrors` in `serve.go`, the `tools` and `workspace`
fields in the config and its schema. What #774 (OIDC sign-in, external logout) did do is land in `server.go`
and in seven configuration files that carry our fields; it merged textually clean, but signing in through
the web UI still has to be proved by hand on both machines. Pavel also deleted `packaging/nfpm-desktop.yaml`
and `scripts/build-desktop-packages.sh` in these five releases, and the layer does not carry them back.
Gates after it: `gofmt` silent, `go vet` clean on three tag sets, three builds pass, the gateway 103.1 s
under `-race`, `external/httpserver` 83.0 s, `internal/session` 67.9 s, `internal/config` 5.4 s,
`internal/serve` 2.3 s.

The rebase onto 1.4.45 (25.11.2026) was the fifth and the cheapest: six releases (1.4.40 ... 1.4.45), 103
upstream files, +4 369/-494, and only **two** of them ours - `cmd/coddy/runtime_ipc_http.go` and
`internal/agent/react.go`. Git replayed 248 commits without a single conflict; the two overlapping files
needed no hand work either, because the hooks sit in places the six releases did not touch. What came in:
JPEG screenshots with fewer futile retries, a reload and copy-link pair in the desktop menu, session
management from the CLI, quieter metrics builds without PSI, Kimi tool-call recovery with fewer
sign-outs, and a refreshed shell environment before commands. The last three matter to us in practice:
we run on Kimi, we manage sessions through `/resume`, and we execute commands through that shell. Gates
after it are the same set, plus the new tests below.

The rebase onto 1.4.51 (27.11.2026) brought one large feature and five fixes. Six releases (1.4.46 ... 1.4.51), 255 upstream files, +26 278/-1 636, and 131 new files of which 98 are the
interface: JavaScript extensions with streams, MCP cards and settings - a store under
`$CODDY_HOME/extensions`, a `--extension` flag, eleven `/coddy/extensions...` routes and a new
`extension_values` configuration key. Fifteen files overlapped with ours and exactly one conflicted -
the project `README.md`, where our side stayed. The new key is carried by our JSON converters and by
the schema, so saving settings from the web does not wipe it; that parity is the same lesson the
`tools` field taught in November. Of the fixes, two matter to us in practice: a remote token is now
refreshed after a 401 (we drive `--remote` and the swarm), and the ACP connect no longer rewrites saved
model parameters. The rest are interface comfort - a large browser screenshot no longer drops the
extension socket, the phone composer stays steady while a reply streams, inline code reads as a
command to a screen reader. One caution belongs here because it is about rights, not looks: an
extension can rewrite configuration and upsert providers through the config API, so installing one is
installing code with rights.

The rebase onto 1.4.60 (30.11.2026) brought nine releases (1.4.52 ... 1.4.60), 270 upstream files,
+11 605/-2 529, and no change to the shape of our hooks. Twelve files overlapped with ours and two
conflicted: the project `README.md`, where our side stayed, and `cmd/coddy/serve.go`, where our MAX
subsystem entry met his `ManualReady: true` on the swarm entry - both kept, MAX above. His refactor of
`runServe` into `runServeContext(ctx, args, ready)` moves the signal context below the subsystem list;
that is harmless here because a `Run` closure receives `ctx` as a parameter from the supervisor and
never captures the outer one. The desktop and console attach work (#794) lands in the very files we
touched on 12 and 13 November, and the guard that scans every `httpserver.Options` literal for
`ChatMirrors` is what keeps that wiring from rotting. One fix is worth having for the groups alone: a
confined turn now carries `env.ReadPathAllowed` and `session.PathInWorkspace`, so a search inside a
group's directory cannot step outside it by accident - the sandbox we promised groups is now enforced
one layer deeper than before.

### The directory rule: a promise, not a default

Three fixes belong to the same round, all of them found live on 25.11.2026 in one conversation:

| Symptom | Cause | Fix |
|---|---|---|
| every `/resume` into a conversation from another directory was undone in about twenty seconds | `turnDir` returned the gateway's own directory for a direct chat, and `ensureSession` enforced it like a promised workspace, replacing the conversation with an empty one | the directory is enforced only where somebody promised it (a group's `workspace`, or a chat entry that names one); a direct chat keeps whatever conversation `/resume` opened |
| `/context` answered *Пока пусто: сначала пришлите сообщение* to a conversation holding seventy-four messages | the answer keyed on the missing context breakdown alone | with history but no measurement the answer names the message count and says when the measurement appears |
| cards carried `## Объём`, `**все**` and `` `L_POOLS` `` as characters | the history card and transcript are plain text, while MAX renders neither headings nor code spans | `plainText` drops the markers and leaves single underscores alone, because `L_POOLS` is a name |

Where a group **does** promise a directory, `/resume` into a conversation from elsewhere is now refused
with both paths named, instead of replacing it behind the person's back.

### The document seam: two files

| File | Ours | Why |
|---|---:|---|
| `internal/agent/react.go` | +2 | one call beside the pictures' meta writer: a finished `share_file` call also publishes `coddy.files`, so a surface sends the document by artefact id (the MAX gateway's `documents.go`) |
| `internal/session/tool_files.go` | new | `ToolFile`: the artefact a surface may send - it carries no path, so a model has no way to name one |

The new file cannot conflict. The two lines in `react.go` are the whole price, and they sit inside the block that already publishes `coddy.artifacts` for the same call: one artefact, two descriptions, one for the web row and one for the messengers.

### The artefact record: two files

| File | Ours | Why |
|---|---:|---|
| `internal/session/artifacts.go` | +37 −8 | re-sharing the same bytes used to return the first name the artefact was ever captured under, so a chat got a name its file no longer had: `artifactByDigest` finds the record by sha256, and `takeLatestShare` gives it the name and path of the latest share |
| `internal/session/artifacts_test.go` | +49 | `TestCaptureArtifactTakesTheNameOfTheLatestShare`: the record follows the file, not its first capture |

Both carry Pavel's own capture code untouched around ours: the digest was already computed there, so the lookup reuses it instead of hashing the file again.

### Build tags: twelve files, one identical line

`external/gateway/access/acl.go` · `external/gateway/access/acl_test.go` · `external/gateway/access/turn.go` · `external/gateway/gateway.go` · `external/gateway/hub.go` · `external/gateway/hub_test.go` · `external/gateway/proxyutil/proxy.go` · `external/gateway/proxyutil/proxy_test.go` · `external/gateway/replyquote/replyquote.go` · `external/gateway/replyquote/replyquote_test.go` · `external/gateway/sessionstore/sessionstore.go` · `external/gateway/sessionstore/sessionstore_test.go`

Each carries `//go:build gateway || gateway.telegram || gateway.pachca || gateway.max` where upstream has the same line without `|| gateway.max`. Resolution: **add `|| gateway.max` to whatever line upstream has.** `access/turn.go` and `gateway.go` differ in one more line each (an interface assertion, a doc note); same rule.

`.claude/rules/gateway.md` and `.cursor/rules/gateway.mdc` carry that list as prose for the two agent rule trees: add `gateway.max`, keep their wording.

None of these fourteen conflicts today; all of them will the day Pavel touches the tag list. It is the cheapest conflict there is.

### Registration and config plumbing: six files

| File | Ours | Why |
|---|---:|---|
| `internal/config/gateway.go` | +190 | `MaxGatewayConfig` and the `max` field of the gateway struct |
| `external/gateway/serve.go` | +20 | the MAX case in the gateway constructor: build the bot from config, or skip it |
| `cmd/coddy/serve.go` | +19 | the `serve.KindGatewayMax` descriptor and its banner line — *Pavel too* |
| `internal/config/config.go` | +6 | `cfg.Gateways.Max.Normalize()` and `.Validate()` — *Pavel too* |
| `internal/serve/subsystem.go` | +1 | `KindGatewayMax Kind = "gateway.max"` — *Pavel too* |
| `internal/logger/component.go` | +1 | `ComponentGatewayMax = "gateway.max"` |

Keep upstream's structure and re-add our hook at the same logical place. In `cmd/coddy/serve.go` that already meant adopting Pavel's own form: the banner writes to an `io.Writer` now, not to `os.Stderr`.

### Config schema and the settings UI: four files

| File | Ours | Why |
|---|---:|---|
| `internal/config/config.schema.json` | +117 | the `gateways.max` block — *Pavel too* |
| `internal/config/jsondto.go` | +39 −2 | `MaxGatewayJSON` mirroring the config — *Pavel too* |
| `internal/config/ui_schema.go` | +64 −2 | the MAX settings block and `maxUserGroupProps` — *Pavel too* |
| `internal/config/testdata/ui_schema.json` | +150 −2 | the testdata the UI-schema test compares against — *Pavel too* |

Before merging by hand, check whether the schema or the testdata is generated: a regenerated file beats a hand-merged one.

### Dry-run probes: three files, all additive

`internal/dryrun/network.go` (+107: `maxProbes()`, `GET /me`, and MAX takes the raw `Authorization` without `Bearer`) · `internal/dryrun/dryrun_test.go` (+61) · `internal/dryrun/dryrun.go` (+1: `probes = append(probes, r.maxProbes()...)`). All three are on Pavel's side too; our blocks are self-contained and re-add cleanly.

The two surfaces that build an interface of their own take the same field, or the chat shows an answer without its question: `cmd/coddy/runtime_ipc_http.go` (+8 −1: the window attached to a running service) and `cmd/coddy/desktop_cmd.go` (+6 −1: the window that owns the home). Both carried `Mirror` *and* `AddTurnMirror` at once, the double road removed from `cmd/coddy/serve.go` on 12.11; they now carry `ChatMirrors` instead, and a guard test `cmd/coddy/surface_mirror_test.go` (+79) scans every `httpserver.Options` literal in the package, so a forgotten field fails CI instead of a live window (13.11.2026).


### Chat mirrors: seven files, all additive, and one guard

`external/httpserver/bridge.go` (+12 −1) · `external/httpserver/serve.go` (+21) ·
`external/httpserver/serve_http.go` (+1) · `external/httpserver/server.go` (+13 −1) ·
`internal/serve/runtime.go` (+92) — the way back: a turn started in the web UI is
published into the MAX chat its session is bound to. `internal/serve/runtime.go`
carries `chatMirrors` with `AddTurnMirror`/`TurnToChats`/`SayToChats`; the http
server gets `Options.ChatMirrors`, `Server.chatMirrors` and `Sender.extra`, declared
in a file **without a build tag** (a tagged declaration broke the stub build), and
forwards to the mirror on both paths that start a turn. All five are on Pavel's side
too; our blocks are self-contained and re-add cleanly.

The round of 20.11.2026 lives in `external/gateway/max`: `mirror.go` gained
`mirroredTyping`, so the "typing…" hint is posted for a turn started on another
surface too — the chat id it needs is learned from inbound messages (`chatIDs`),
and `Say` marks what it delivered so the conversation watcher (`chatwatch.go`)
does not repeat the same line.

The round of 21.11.2026 keeps the cards of a turn's tool calls out of a group:
`sender.go` reads `config.ToolCardsHidden`, a chat entry's `tools: show|hide`
with the default taken from the chat id's sign, and a card-less group still
hears one line when a call did not run — without the command, which is what the
cards were hidden for. `GatewayChatConfig.ToolCards` is the field, carried
through the JSON settings so the form does not wipe it.

### Documents: nine files

`README.md` (+108 −106) is our fork's own front page: **ours by intent — take our side on a conflict**, and read their diff only for structural changes (`git diff <base>..upstream/main -- README.md`). Today that cost two of Pavel's paragraphs (Homebrew, a Metrics row); a fork's README is not the place to track them.

Seven documentation rows are additive: the page `surfaces/max.md`, its navigation entry and the `gateways.max` reference rows, in both languages — `docs/README.md`, `docs/nav.yaml`, `docs/reference/config.md`, `docs/ru/README.md`, `docs/ru/nav.yaml`, `docs/ru/reference/config.md`, and `docs/ru/config-descriptions.yaml` (+51, the generator's source). All seven are on Pavel's side too; conflicts here are textual and cheap.

`AGENTS.md` (+2) is **ours by intent**: the rule that the MAX dossier is read before the internet, and that what the web gave us goes back into it the same day. It belongs in the repository's own instructions, because a rule that lives only in memory does not survive a fresh session.

### Two one-liners

| File | Ours | Why |
|---|---:|---|
| `internal/skills/bundled/configure-coddy/SKILL.md` | +1 −1 | MAX named among the gateways — *Pavel too* |
| `Makefile` | +3 −1 | `gateway.max` in `TEST_TAG_SETS` and in the tag comment — *Pavel too* |

## The 1.4.73 rebase: ten releases, three conflicts

`1.4.64` — `1.4.73` landed between 06.12 and 08.12.2026, ten releases in two days: the Extensions API v2 with
wazero backends (#802), a session goal tool (#819), editing workspace text files in the web UI (#813),
recovering the web UI when a remote is offline (#820), preserving the YAML layout on a Settings save (#821),
tilde expansion in filesystem paths (#815), prompt-cache prefixes kept across Codex turns (#807), heading
navigation and presentation work (#804, #814) and Cursor through ACP (#797). 451 files, +29 600/−1 717
outside `ui`; in the directories this layer touches — `internal/config`, `internal/agent`,
`internal/session`, `external/httpserver`, `internal/serve` — 125 files, +10 827/−477.

A trial merge before the rebase predicted exactly three conflicts, and the rebase produced exactly those:

| File | Conflict | Resolution |
|---|---|---|
| `README.md` | both sides wrote it | ours, as always: the layer's map is this repository's README by intent |
| `cmd/coddy/serve.go` | each side added a subsystem entry in the same place | both kept: his `KindGatewayExtensions` (a channel an extension supplies) and our `KindGatewayMax`; his move of `installStartupExtensions` above `Resolve` accepted |
| `internal/serve/subsystem.go` | the `Kind` constants | both kept |

Everything else auto-merged, our hooks included: `Gateways` still travels through `jsondto.go` upstream (13
mentions), `ui_schema.go` grew a `cursor` provider and new eviction settings and kept our properties, and the
hub files (`bridge.go`, `questionhub.go`, `permissionhub.go`, `server.go`) merged without a word. Two things
came out of the rebase worth saying out loud: the conflict resolution itself left a doubled brace and a
literal newline inside a print string in `cmd/coddy/serve.go` — both mine, both caught by `gofmt` and the
build before anything was installed, and fixed in the follow-up commit `977a0d4d1`; and the replay carries
that fix forward, so an intermediate commit of the rebased history does not compile even though the tip does.

## The 1.4.91 rebase: eleven releases, one conflict in our own README

`1.4.80` — `1.4.91` landed between 12.12 and 14.12.2026: eleven releases, 508 files, +30 277 / -2 879. The move was measured before it was made — the intersection of those 508 files with our 235 was 16 files, and a three-way merge of every one of them found a single conflict, in `README.md`, which is ours by design. The other fifteen merged on their own: five documentation pages, `external/httpserver/server.go`, `internal/agent/react.go`, `internal/config/config.schema.json` with `jsondto.go`, `ui_schema.go` and its `testdata/ui_schema.json`, and the bundled `configure-coddy` skill.

The substance of the window is Pavel's multi-folder Projects and project-based History (`#844`) — the same ground our configuration touches, since it is the schema, the converters and the workspace fields where our `gateways.max`, `chats[].workspace` and `chats[].tools` live — and the JavaScript tool scripts (`#845`) with the responses fix (`#846`). So the hooks were re-checked one by one after the move and before the build: `ToolFilesMeta` in `internal/agent/react.go`, `ChatMirrors` in `external/httpserver/server.go`, `AddChatMirror` and `SayJobReport` in `internal/serve/runtime.go`, `ToolCards` in `internal/config/jsondto.go`, `gateways` in the schema. All present; `gofmt`, `go vet` on three tag sets and the three builds passed, and the adapter's race suite ran green.

## The 1.4.80 rebase: seven releases, no conflicts

`1.4.74` — `1.4.80` landed between 08.12 and 12.12.2026. The move was measured before it was made: `git merge-tree` compared the 111 files Pavel touched in that window with ours and found two in common — `Makefile` and `internal/agent/react.go` — so the rebase walked through without a single conflict. The substance of the window is the Extensions API v2 (a WASM guest runtime and the channels on top of it), which is exactly the ground the v3 lab stand was built on. The hooks this layer depends on were re-checked one by one before the build — `ToolFilesMeta`, `Gateways.Max`, `ChatMirrors`, `AddChatMirror`, `SayJobReport`, `WaitingQuestionOf`, `WaitingPermissionOf`, `ToolCardsHidden`, `identityNote`, `holdConversation`, `watchGrace` — and the gates after the move were green: `gofmt`, `go vet` on three tag sets, and the adapter's own race suite.

## The 1.4.63 rebase: eight files, one conflict

`1.4.62` and `1.4.63` arrived on 05-06.12.2026 - two releases in one evening, seven commits. They brought
composer mode remembered per chat (#805), the chat and project in the browser tab title (#806), live tool
arguments while a call is being prepared (#808), delegated subagents talked to directly with siblings
exchanging messages (#809), and clickable URLs in the console (#812); plus two CI fixes of Pavel's own.

The overlap with our layer was seven files, and only two of them are code: `internal/agent/react.go`,
where our `ToolFilesMeta` hook rides, and `external/httpserver/scheduler_http.go`, where the `catchup`
trigger label lives. Both merged without a conflict - upstream changed other functions in them. The
remaining five are ours by intent (`README.md`, `docs/README.md`, `docs/nav.yaml` and the Russian twins),
and `README.md` was the one conflict: taken our side, as the map above says.

Nothing of ours was dropped by the move: every hook was checked by name after the rebase, the three build
tag sets compile, and the gateway's own suite passes under `-race`.

## The quotation carries its own picture

A reply to a photograph holds no text at all: the picture sits inside the quotation, under
`link.message.attachments`. Until 05.12.2026 the adapter named the link's `text` and nothing else, so a
person answering "this one" sent a sentence with no question behind it - their client showed the quoted
photograph, the agent saw an empty quotation and had to ask which picture was meant. Nothing in that path
touched a file upstream owns: the wire type (`model.go`), the note in the surface prompt (`replyquote.go`)
and the intake (`dispatch.go`) are all ours. The attachment is now read from the same place the text is,
fetched into the conversation's `Max-in/Media`, handed to the model as a part of the turn, and named under
its own heading so a quoted picture is never mistaken for a new attachment. When the fetch fails the note
says so instead of promising a picture the agent does not hold.

## One command for the whole cycle

`scripts/maxgw-update-all.sh` (Unix) and `scripts/maxgw-update-all.ps1` with its `update.cmd` wrapper
(Windows) do what used to be done by hand: ask the Coddy repository for its newest tag, ask the layer
repository for its newest commit, compare the published release with the one in hand, download what
changed, apply the layer, build, install and restart.

Two identities are kept apart on purpose. `MANIFEST.tsv` binds the replaced files to the one Coddy
version they were built for. `RELEASE` names the package release: the sha256 of every published file,
its own excluded, because a file cannot carry its own digest. The split exists because a release that
only touched a root script - an update script, a README, the publication list - changes no manifest row,
and the updater would have reported "nothing to do" while the fix stayed undelivered.

Two refusals are built in on purpose. A layer applies to exactly one Coddy version - the manifest
carries a sha256 of every file it replaces - so the script stops with exit code 3 when upstream has a
tag newer than `BASE_TAG`, and says a new layer is needed instead of half-applying one. And a restart
happens only with `--install` / `-Install`: `--check` and `--apply` never touch a running service.

## The generated reference

`docs/reference/max-gateway-api.md` and its Russian twin are **generated from the adapter's own source
comments** by `scripts/gen-max-api-reference.py` (`--lang en|ru|both`, run from the Coddy tree root).
Nobody edits them by hand. Change a signature, a constant or a doc comment in `external/gateway/max/*.go`
and regenerate both files in the same commit, or the reference starts describing code that no longer
exists — and a reference that lies is worse than no reference, because it is believed.

## Files we add outright

  The count is in the opening rule above and is recomputed on every release; a second copy of it here
  would only be a second number to keep true. What the new files are: `external/gateway/max/*`
  (transport, client, poll, sender, dispatch, commands, the published hints, `/stop`, `/resume`, the
  history card, incoming files, media, model, tests, benchmarks), `external/gateway/serve_max.go`,
  `external/gateway/serve_max_stub.go`, `external/gateway/sessionstore/*`,
  `internal/session/session_origin.go`, `internal/session/tool_files.go`,
  `internal/session/turn_answer.go`, `internal/agent/tool_files.go`, `features/gateway_max.feature`,
  `docs/surfaces/max.md`, `docs/ru/surfaces/max.md`, `ARCHITECTURE.md`, `ARCHITECTURE.ru.md`,
  `README.ru.md`, `scripts/maxgw-update.sh`, `scripts/maxgw-update-all.sh` with its Windows twins, and
  the two files of this procedure: `docs/MAX-OVERLAY.md` and the generated
  `docs/reference/max-gateway-api.md` with its Russian twin.

## CI: the upstream security workflow is disabled

`.github/workflows/security.yaml` came with the mirror and watches `main`, which
here is a copy of upstream. Its last publishing steps push SARIF into GitHub code
scanning, and code scanning is not available for a private repository on the Free
and Pro plans: every trusted run of that workflow ended red with `Code scanning is
not enabled for this repository` while `make security` itself passed. A
permanently red check hides a real failure behind itself, so the workflow is
turned off in this repository:

```sh
# what was done, and how to undo it
PUT /repos/mrbp-20/M-G/actions/workflows/security.yaml/disable
PUT /repos/mrbp-20/M-G/actions/workflows/security.yaml/enable
```

`.github/workflows/security-max.yaml` takes its place: the same `make security`
(one script, one gate, pinned versions and thresholds), run over this branch
instead of the mirror, with the reports artifact and the job summary kept. SARIF
publication there is opt-in through the repository variable
`ENABLE_CODE_SCANNING` — set it to `true` where code scanning exists (a public
repository) and the two upload steps start running; until then the job summary
states that the publication was skipped, so the skip cannot pass unnoticed.

What the scanners said on 17.10.2026, for the record: trivy and semgrep clean,
and govulncheck one module-level finding — `GO-2026-5932`, the unmaintained
`golang.org/x/crypto/openpgp` package. Nothing imports it (this code uses
`argon2` from the same module), so the gate, which trips at `symbol` level,
correctly stays green.

## When the conflict actually happens

```sh
git rebase upstream/main            # stops on a conflict
git status                          # the files below
# open this file, read the row of the file, keep their structure and re-add our hook
git add <file> && git rebase --continue
```

`git rerere` is enabled in this clone (`rerere.enabled`, `rerere.autoupdate`), so a conflict we have already resolved once is resolved by git the next time.

If a file here stops needing our change — because upstream took it, or because the feature moved into a new file — delete its row in the same commit. A stale map is worse than no map.

## Updating

`scripts/maxgw-update.sh` owns the cycle; its header lists the modes.

- `--check` and `--dry` are safe unattended: the first reports what is new upstream and how many files would conflict (exit 1 when behind), the second rehearses the rebase in a throwaway worktree and leaves the real tree alone.
- `--apply` rebases this branch onto `upstream/main`; `--build` proves the result (gofmt, vet, the release build, the adapter tests).
- `--install` only stages: it proves the candidate runs this configuration, copies it beside the installed binary as `coddy.incoming` and reports both versions. **The service keeps running the build it has.** This is what a person's «собирай и ставь» means, and the command is built that way on purpose: on 12.12.2026 one command that both staged and restarted let that word restart the service, and the same rule had already been written into the error register three times (items 12, 14 and 30) without holding. The fence is the command now, not the promise.
- `--restart` is the half that touches the machine, and it happens on a separate word. It backs the installed binary up under the name of the build it holds (not the one replacing it — a file called `…max.222.bak` that holds max.220 is a trap at rollback time), then hands a detached shell the rest, because Coddy runs the script from inside the very process it replaces: that shell finds the service by reading `/proc` (never `pkill -f`, whose pattern sits in the restarter's own command line — 12.11.2026), stops it, renames the staged build over the installed one (atomic, and it cannot meet ETXTBSY, which a plain copy met on 11.11 and again on 12.12), starts it again, waits for the port and restores the backup and starts that if the port stays silent. With nothing staged it simply restarts the binary in place. `MAXGW_INSTALL_DRY=1` prints the whole plan of either — paths, port, backup name, the five steps — and touches nothing.
- The version stamp is `<nearest upstream tag>-max.<our commit count>`, e.g. `1.3.17-max.17`: `coddy -v` says which upstream release this build sits on, and semver comparisons order our builds correctly.

**Never run `coddy update -y` against the official repository.** It installs an official release, which has no MAX gateway, and the running service would lose the gateway. `coddy update --check` is safe and useful — it only reports Pavel's latest release.

Once our own releases exist in a public repository, `coddy update --repo <ours>` becomes the native path: the updater takes its releases from `-repo`, expects `coddy_<version>_<goos>_<goarch>.tar.gz` with `SHA256SUMS` beside them, and sends no token — hence the release repository has to be public.
