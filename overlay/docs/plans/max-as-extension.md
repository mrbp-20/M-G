# MAX as a channel extension: migration plan

Status: proposed, nothing built yet. Written 13.12.2026 after three independent studies of the
contract, our layer and the reference adapter.

Facts on both sides of the table:

| Side | What it is |
|---|---|
| Our layer | `mrbp-20/MX-Gate-Code`, base Coddy 1.4.80, running binary `1.4.80-v3.260-groups`, 234 files against the base (176 new, 58 replaced) |
| The contract | API v3 messenger channels in PR `coddy-agent#833`, head `463b5d9ef` |
| The reference adapter | `coddy-extentions/messenger-extensions/max` (Anton's package, ~500 lines of Go) |

## 1. Why move at all

The layer is a patch of the core. Every upstream release costs a rebase, a re-resolution of the same
conflicts (`README.md`, `cmd/coddy/serve.go`, `internal/serve/subsystem.go`) and a full re-test of
234 files. Worse, a growing part of it now duplicates what the host itself is responsible for:

| We wrote | The host now does it |
|---|---|
| `splitText`, `sentUnits`, `unitsFitForSend` (UTF-16 cutting of the rendered text) | `internal/channel/delivery.go:216` — binary search on `channel.measure`, cut by paragraph, keys `key`, `key:2` |
| `outbox`, `delivery.go` parking, retries 2/4/8 s | `internal/channel/outbox.go` — 50 answers, 24 h, 5 attempts, immutable attachment snapshots |
| `dupGuard` | `internal/channel/service.go:343` — key `conversation\x00message.key`, window 256, in-flight merge |
| `chatwatch`, `turnMarks`, `selfPosted`, `lateanswer` | `internal/serve/extension_messenger_mirror.go` — one mirror, 3 s settling window, idempotent `OriginID` |
| `identityNote` | `extension_messenger.go:167` — `Peer` with `display`, `user_id`, `chat_id`, `is_group`, `is_admin` as untrusted turn context |
| `incoming.go` names/limits, `media.go` downloads | `extension_messenger_files.go:90` — unique names under `.coddy/messenger/<session>/`, limits checked before reading, images as `ImageParts`, quoted attachments included |
| `pacer`, `writeGap = 500ms` | `limits.writes_per_second` (2) and `requests_per_second` (30) |
| `typingKeepAlive` | `features.typing` → `channel.typing` |

A package no longer touches the core: the adapter is a WASM backend with a ZIP manifest, installed by
configuration, upgraded independently, restingarted by the existing supervisor.

## 2. What the host gives a channel — facts

Manifest (`internal/extensions/manifest_v3.go`, `manifest_v2.go:84`): `id`, `driver: "messenger"`,
`limits{text_units, writes_per_second, requests_per_second, document_bytes, video_bytes, audio_bytes}`,
`features{files, cards, edit, typing, measure}`, `permissions_surface`, `questions_surface`,
`ask_timeout_ms`, `retry{text_ms, media_ms, media_errors}`, `workspace`, `workspaces[chat_id]`,
`settings`, `webhook{algorithm, secret_env, signature_header, audience, issuer}`.
Scopes for a messenger: `channels.serve` **and** `channels.deliver`, plus `blobs`, `kv`, `net.fetch`,
`crypto.hmac` as needed. Default limits are MAX's own numbers: 4000 UTF-16 units, 2 writes/s,
30 requests/s, 50 MiB document, 250 MiB video, 256 MiB audio.

Backend operations the host calls: `channel.serve` (long call, restart after 5 s), `channel.health`
(required `{"ok":true}` before a start), `channel.send`, `channel.file`, `channel.edit` (declared,
never called — see §3), `channel.typing`, `channel.ask` + `channel.ask_cancel`, `channel.measure`.

Guest-side calls: `channel.deliver` (turns a message into a turn, `async:true` for a bounded inbox),
`channel.answer` (binds an answer to `ask_id` + conversation + optional user, applies the timeout),
`channel.stop`, `channel.health`, `blob.*`, `kv.*`, `net.fetch`, `sessions.*`, `time.now/sleep`.

Environment: wazero, 64 MiB guest memory, request ≤4 MiB, answer ≤8 MiB, no filesystem, no processes,
no direct network — only `net.fetch` with a host allowlist, `${SECRET}` substitution from
`backend.secret_env`, `ca_file` from the package, `proxy: inherit|none`.

## 3. What the host does NOT do — verified gaps

| Gap | Evidence | Consequence for us |
|---|---|---|
| **No tool-call events reach a channel** | `grep ToolCall` over `internal/channel/`, `sdk/messenger/`, `internal/serve/extension_messenger*.go` finds only file collection (`extension_messenger_files.go:193`, `:261`) | Our tool cards (⚙️ command, «Подробности», folding, cap 12) have no place in the contract |
| **No step narration** | the host sends the resulting answer once (§`extensions.md:903`) | Our "each step closed by a tool call becomes its own message" (`segments_test.go`, variant A of 12.12) is not expressible |
| **`channel.edit` never called** | `grep '\.Edit('` over `internal/channel/`, `internal/serve/` is empty | Card renaming (`setTitle`) and folding repeats (`foldCards`) are impossible |
| **No ACL / access control** | no `access`/`admins`/`user_groups` in the v3 manifest; `Peer.IsAdmin` is informational (`service.go:29-33`) | `default_access`, `user_groups`, `isolation`, per-chat `access` must be rebuilt inside the adapter |
| **No per-chat settings** | `settings` is one opaque channel-wide map (`manifest_v2.go:95`); the only per-chat map is `workspaces` | Our `chats[].tools: hide`, per-chat isolation have no home |
| **No commands** | `grep -i command` over `internal/channel/`, `sdk/messenger/`, `extension_messenger*` is empty | `/help`, `/model`, `/resume`, `/clear`, `/context`, menu of 11 — ours to rebuild, `/stop` has `channel.stop` |
| **No session rebinding** | the conversation→session map is the host's (`service.go:621`) | `/resume` (show another conversation in this chat) has no door |
| **No history card** | no transcript API in the channel contract; `sessions.read` reads but does not re-bind | The «── беседа … · N сообщений ──» card is gone unless rebuilt through `sessions.read` without switching |
| **No scheduler report delivery** | `SayJobReport` is our hook in `internal/serve/runtime.go`; the mirror publishes only sessions the channel bound | «⏰ Задание: …» reports are lost unless a job runs in the chat's own session |
| **Free-form answer only for questions** | `asks.go:128-131` accepts `text` only for `kind=="question"` with `custom:true` | Permission cards keep choices only (we already ask only choices) |

## 4. Behaviour by behaviour: where each goes

Legend: **host** — the host already does it, delete ours; **adapter** — moves into the extension;
**lose** — no door in the contract today; **ask** — worth a request to Anton.

### Transport and delivery
| Our behaviour | Where it goes |
|---|---|
| Split 4000 UTF-16 units in the rendered form | host (`channel.measure` + `Sender.Split`) |
| Retries 2/4/8 s of text, same idempotency key | host (`retry.text_ms`) |
| Parked answers, 50/24 h/5 attempts | host (`outbox.go`) |
| `dupGuard` | host (delivery dedupe) |
| `/stop` cancelling a turn | adapter parses the command, calls `channel.stop` |
| Typing indicator for the whole turn | adapter `Typing` (host asks; we must also answer `active:false` — Anton's package never turns it off) |

### Presentation
| Our behaviour | Where it goes |
|---|---|
| One card per call, folding repeats, cap 12, «Подробности» with pages | **lose** (no tool events, no `channel.edit`) → see §8 ask 1 and 2 |
| Steps as separate messages, answer last | **lose** (host sends one answer) → §8 ask 6 |
| Stripping assistant-content markers, `plainText` | host passes text as given; `format: "markdown"` stays; `plainText` becomes dead |
| `quietLinks` (zero-width space after a dot in `name.ext`) | **adapter** — must be applied to message text *and* to file captions (Anton's package applies it to text only, `files.go:149`), because the host measures what the adapter reports through `channel.measure` |

### Questions and permissions
| Our behaviour | Where it goes |
|---|---|
| Permission card with options, answer bound to a person | host (`channel.ask`/`channel.answer`) |
| Question card with A/B/C + «✍️ Свой ответ» | host + adapter: `options`, `custom`, `multiple`; the adapter renders buttons and sends `text` back |
| Re-ask after the chat was switched elsewhere | moot — the chat cannot be switched |
| Mirrored card closing with «✅ Ответ дан в другом окне» | moot |

### Files
| Our behaviour | Where it goes |
|---|---|
| Incoming files to `Max-in/…`, unique names, limits, video via `/videos/{token}` | host saves with unique names; **adapter** still resolves `video` attachments through `/videos/{token}` and picks the mp4 rendition (`files.go:39-62`) |
| Video duration (ms vs µs, plausible bitrate) | **adapter** — Anton's code drops `duration` entirely |
| Outgoing as `file` with a whitelist, refusal text, caption clipped to the limit | **adapter** — no whitelist, no clipping today |
| `attachment.not.ready` → retry the message only | **adapter** returns `transient+replayable+retry_after_ms`; the host repeats per `retry.media_ms` (verify, §7) |
| Photo path (`type: "image"`) vs document | **adapter** — Anton sends everything as `file`, pictures arrive as documents |
| «⚠️ Файл «…» не ушёл» | host warns by `settings.file_error_template`; our wording is ours to set |
| One file per message, `freshFiles` against a repeated completion report | **adapter**, cheap guard |
| Quoted picture of a replied-to message | host: `reply_to.attachments` are read as blobs and images reach the model (`extensions.md:899`); adapter must fill `reply_to` with attachments |

### Policy, groups, state
| Our behaviour | Where it goes |
|---|---|
| `access` (all / admins / group:<name>), `user_groups`, `default_access`, per-chat `access`, `isolation: admin/individual` | **adapter**, rebuilt on `settings` + `kv`; see §7 risk 5 |
| Group entry needs an absolute `workspace`; refusal with both paths | host (`workspace`, `workspaces`, `SameWorkspacePath`) — good news: contract matches our rule |
| `bot_added`/`bot_removed` letters to admins, «в этой группе я молчу» | **adapter** (`admin_ids` setting, like Anton's `adapter.go:90`) |
| No tool cards and no steps in a group | trivial: there are none anywhere; «no cards in group» stays a policy for our own card renderer |
| Chat ↔ conversation binding, `/clear`, `/resume`, history card | host binds per conversation; **`/resume`, history card — lose** unless §8 ask 4 |
| Scheduler reports «⏰ Задание» | **lose** unless §8 ask 5 |
| Menu of 11 commands with admin marks, `/help` split | **adapter**: publish `PATCH /me/commands` at start, answer `/help` itself, forward the rest |

## 5. Shape of the extension

A separate Go module, built by `messenger-extensions/build.sh` into `max.zip`, installed through
`extensions.packages` — never a patch of Coddy.

```
max-channel/
  manifest.json         api 3, driver messenger, limits, features, retry, settings, net.hosts, secret_env
  adapter.go            Serve (long polling, marker in kv), Send, SendFile, Edit(noop), Typing, Ask
  poll.go               GET /updates, marker, backoff, message_created / message_callback / bot_added / bot_removed
  translate.go          update → channel.deliver payload (peer, message, reply_to with attachments)
  send.go               POST /messages, quietLinks, format, disable_link_preview
  files_out.go          upload → token → message, kind whitelist, caption clip, photo vs file, replayable
  files_in.go           GET /videos/{token}, duration, blob.create/write, name fallback
  cards.go              inline_keyboard rendering, ask_id in kv, custom answer capture, "Ответ получен"
  policy.go             ACL from settings+kv: allowed chats, admin list, workspace promise checks
  commands.go           menu publish, /help, /stop → channel.stop, refusals
  health.go             GET /me
```

State lives in `kv` (marker, `mid` per card, pending asks, ACL cache) and `blobs` (uploads for retry).
Secrets: `MAX_BOT_TOKEN` through `backend.secret_env`, Минцифры root through the package `ca_file`,
hosts allowlist: `platform-api2.max.ru`, `iu.oneme.ru` (upload), `i.oneme.ru` (media) — under 32.

## 6. Milestones

| # | Milestone | Proof of done |
|---|---|---|
| M0 | Inventory of contract, layer, reference adapter | this document (done) |
| M1 | Gap letter to Anton (§8) | issue/comment posted; his answers recorded as decisions |
| M2 | Skeleton: poll, deliver, send text, health, marker survives restart | a message in MAX reaches a Coddy turn, the answer comes back once |
| M3 | Files both ways: upload/download, whitelist, caption, photo path, video duration, replayable | photo arrives as photo, `.exe` refused with a sentence, a 100 MB file refused with the size |
| M4 | Cards: permissions and questions with buttons and custom answers | a permission card in «спрашивать», answered by button and by text |
| M5 | Policy: ACL, admin letters, refusal text, workspace promise, `/stop` | a stranger's group gets a refusal, an admin gets the letter |
| M6 | Commands: menu, `/help`, `/stop`; `/model`, `/context` if the state lives in kv | menu shows 11, admin marks visible |
| M7 | Bench: extension beside the layer on the Tesla lab, second bot (Merlen's, with her consent as before), same six checks | side-by-side protocol of what each does and does not |
| M8 | Cutover: layer gateway `enable: false`, extension enabled — atomically, one token only | version string, one listener, one bot connection, no duplicate answers |
| M9 | Retire the layer for transport; keep only what the contract still lacks (cards, `/resume`, reports) until §8 lands | the layer shrinks to a decision, not a pile of files |

Sequence matters: M7 cannot start before M4, and M8 must not run while two processes share one bot
token — the October lesson with two pollers on one token.

## 7. Risks and unknowns

1. **64 MiB guest memory** — a 50 MiB document cannot be held at once; uploads must stream through
   `blob.create` + `net.fetch` with `body_handle`, downloads through `ResponseBody: "handle"` (Anton's
   `files.go:63` does exactly that with a 600 s timeout).
2. **TLS** — Минцифры root is not in the system store; the package must ship `ca_file`. Unknown: does
   `ca_file` apply to every `net.fetch` of the package (should, per `manifest_v3.go:36-60`).
3. **Upload host allowlist** — `iu.oneme.ru` is a different host from `platform-api2.max.ru`; the
   allowlist has 32 slots, we need three.
4. **Unknown: does the host retry `channel.file` per `retry.media_ms`?** Documented only as
   "retried with `replayable`", the attempt count is not named. Must be measured on the bench, not
   guessed.
5. **ACL rebuilt in the adapter** — a refusal is our own message; `channel.deliver` is simply not
   called. That means a stranger sees «в этой группе я молчу» and nothing else — same as today.
   The per-chat flags (`tools: hide`) move into our own `settings` JSON, edited by hand, no settings UI.
6. **`/resume` and the history card** — the sharpest loss: with several conversations per person,
   the chat is pinned to one. Mitigation if Anton refuses: a command `/new` that starts a fresh
   conversation is impossible too; the only door is the web UI.
7. **Scheduler reports** — without a contract hook we either run digest jobs inside the chat's session
   (they would then be mirrored) or lose the «⏰ Задание» line.
8. **Two bots, one machine** — during the bench the lab must run on Merlen's token on Tesla, as in
   December; the production bot must never be polled twice.

## 8. What to ask of the contract (each: why, and what we do if refused)

1. **Tool-activity events to a channel.** A host call or notification carrying `ToolCallID`, `title`,
   `status`, `kind` and the collected output, so an adapter can show «⚙️ <command>» and a details
   button. Currently the only place tool calls exist is file collection. If refused: the person sees
   only the answer; our cards die with the layer.
2. **`channel.edit` actually wired.** Declared in `features.edit` and never called
   (`internal/channel/delivery.go:28` defined, no caller). Needed to rename a card once the arguments
   arrive and to fold repeats. If refused: one message per tool call, no folding.
3. **Per-chat policy map** — a `policies: {chat_id: {…}}` in the manifest, or documentation of the
   intended way to run a channel with an allow-list. Today `workspaces` is the only per-chat map.
4. **Conversation rebinding** (a `sessions.bind`-like host call) so `/resume` and the history card can
   exist. If refused: the chat is one conversation, switched only in the UI.
5. **Scheduler and background reports into a channel** — the analogue of our `SayJobReport`, or the
   mirror extended to sessions a job owns for a person.
6. **Streamed narration**: let an adapter send pieces of an answer as they appear, not one block. If
   refused: the answer arrives whole (which is still better than losing it).

## 9. Effort, honest

M1 half a day. M2–M3 three to four days (the transport quirks are where our scars are). M4 two days.
M5 two days. M6 one to two days. M7 two days (bench, protocol, second bot). M8 half a day plus a night
of watching. M9 depends on Anton's answers. Total ≈ 2.5–3 weeks of work, and the deadlines are his.

## 10. What has to be decided before the first line of code

1. Do we accept losing tool cards and step narration (M2–M4 without them), or do we wait for §8
   answers 1, 2 and 6 before building?
2. Where the extension lives: a module in our private repository (built into a ZIP like
   `messenger-extensions`) or a fork of `coddy-extentions` with our `max` package replaced.
3. Whether the bench runs on Tesla with Merlen's bot again, and whether the layer stays installed
   but disabled after the cutover — our rollback.
