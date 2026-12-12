# MAX gateway for Coddy — an overlay layer

**Русская версия: [README.ru.md](README.ru.md)** — тот же документ по-русски.

This is not a copy of Coddy: a layer of 211 files adds a gateway for the MAX messenger to Coddy. Coddy
itself comes from its own repository —
[coddy-project/coddy-agent](https://github.com/coddy-project/coddy-agent). The layer is applied on top,
after which a build with the `gateway.max` tag produces a binary with the gateway.

## What is inside

| Item | Why |
|---|---|
| `overlay/` | 211 files at the same paths as in Coddy: 154 new and 57 replaced |
| `MANIFEST.tsv` | for every file: path, kind, sha256 of the Coddy 1.4.80 file, sha256 of ours; 212 manifest rows in all, the header included |
| `apply.sh` | version check, layer application, build (Linux, WSL2) |
| `apply.ps1`, `apply.cmd` | the same for Windows: PowerShell and a cmd wrapper |
| `VERSION` | the Coddy version the layer fits, and the layer's own version |
| `LICENSE` | MIT |

Beside the code the layer carries its documents: `docs/surfaces/max.md` with its Russian twin,
`docs/MAX-OVERLAY.md` (the layer map: what lies where and why), `docs/max-dossier/` (the MAX platform
dossier), the checks in `.github/workflows/`, and the acceptance test `features/gateway_max.feature`.

The gateway's behaviour is described in `docs/surfaces/max.md` with its Russian twin: a message sent to
a busy conversation is kept and waits for its turn with a promise in the chat, a browser question is
asked in the chat again after a switch, and the switch card says the conversation waits for an answer
instead of calling that work.

## What you need

- **Coddy 1.4.80** — tag `1.4.80`, commit `284611676`. The layer is pinned to it: it replaces files of the
  original, and on another version they diverge.
- **Go 1.26 or newer** — `go.mod` declares `go 1.26.0` and `toolchain go1.27.3`: if your Go is older
  than 1.27.3, the toolchain is fetched for you (internet access needed). Download: <https://go.dev/dl/>.
- **Node.js 26** (the build is verified on 22.22.1 too) — only if you build the web interface:
  <https://nodejs.org/en/download>.
- **git** — to fetch Coddy from its repository.
- **A MAX bot token** and your MAX id; the **MinCifry root certificate** — without it the TLS connection
  to the MAX API fails (details in `docs/surfaces/max.md` after the overlay).
- About 2 GB of free disk space and internet access.

### Checking the versions, and what to do when yours is older

Check before you install - this is where almost every failure shows up first:

```sh
go version      # 1.26 or newer; 1.27.0 is fine - 1.27.3 comes with it
node -v         # 22 or newer; needed only for the web interface
npm -v
```

Without Go at all the build never starts, so it has to be there before the first run. A version older
than 1.27.3 is no obstacle: `go.mod` asks for the `go1.27.3` toolchain, and Go from 1.26 on fetches it
by itself - with internet access only. That is why the Go 1.27.0 installed by `winget` works: it
downloads 1.27.3 on the first build. If your distribution has nothing close, take the official archive
from <https://go.dev/dl/>.

**Windows.** The shortest way is the system package installer:

```powershell
winget install --id GoLang.Go -e --accept-source-agreements --accept-package-agreements
```

If you need exactly 1.27.3, take the MSI from the same page, as administrator:
`msiexec /i go1.27.3.windows-amd64.msi /quiet`. Without administrator rights, unpack the archive
`go1.27.3.windows-amd64.zip` into `%LOCALAPPDATA%\Programs\Go` and add it to PATH once:

```powershell
[Environment]::SetEnvironmentVariable('PATH',
  [Environment]::GetEnvironmentVariable('PATH','User') + ';' + "$env:LOCALAPPDATA\Programs\Go\bin", 'User')
```

**Linux and WSL2** - the same official archive (ARM machines take `linux-arm64`):

```sh
curl -LO https://go.dev/dl/go1.27.3.linux-amd64.tar.gz
sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf go1.27.3.linux-amd64.tar.gz
echo 'export PATH=/usr/local/go/bin:$PATH' >> ~/.profile
export PATH=/usr/local/go/bin:$PATH
```

After installing, open a **new** terminal window: the old one does not see the new PATH. Then check with
`go version`, which has to answer `go1.27.3` or newer.

**When Go is installed but the installer cannot see it.** The installer writes PATH into the system, but a
terminal window that is already open keeps the environment it started with, so `go` is simply not there.
To confirm that this is the case:

```powershell
where.exe go                                   # empty?
Test-Path 'C:\Program Files\Go\bin\go.exe'    # True?
```

An empty `where.exe` next to an existing file is exactly "PATH not picked up". Two ways out:

- **open a new terminal window** and repeat the command;
- **refresh PATH in the current window** with one line:

```powershell
$machinePath = [Environment]::GetEnvironmentVariable('Path','Machine')
$userPath    = [Environment]::GetEnvironmentVariable('Path','User')
$env:Path    = "$machinePath;$userPath"
go version
```

On Linux and WSL2 the same: `command -v go` and `ls /usr/local/go/bin/go` to check, and
`export PATH=/usr/local/go/bin:$PATH` to refresh (or a new window, which reads `~/.profile`).

The installers look for Go by themselves: first in PATH, then in the usual places -
`C:\Program Files\Go\bin`, `%LOCALAPPDATA%\Programs\Go\bin`, `/usr/local/go/bin`, `~/go/bin`. What
they find is used for that build only, nothing in the system changes, and a line says so: «Go не было в
PATH, но найден…». If your Go sits somewhere unusual, point at it:

```powershell
$env:MAXGW_GO = 'D:\tools\go\bin\go.exe'
```

```sh
MAXGW_GO=/opt/go/bin bash apply.sh --coddy ~/coddy-src --build
```

If it is nowhere to be found, the installer stops and prints how to install it, how to check it, and that
the overlay itself is already applied and does not need repeating.

**Node.js older than 22.** It is needed only to build the web interface. Install it with
`winget install OpenJS.NodeJS.LTS` on Windows, or from <https://nodejs.org/en/download> (or `nvm`) on
Linux and WSL2. If you would rather not, build without the interface by dropping the `ui` tag:

```sh
bash apply.sh --clone ~/coddy-src --build --tags "http,scheduler,memory,cli,gateway.max,swarm"
```

```powershell
powershell -ExecutionPolicy Bypass -File .\apply.ps1 -Clone C:\coddy-src -Build `
  -Tags "http,scheduler,memory,cli,gateway.max,swarm"
```

**The interface is built before the binary.** The `ui` tag embeds the *result* of the panel's build, not
its sources: `app.js`, `styles.css` and the `chunks` directory from `external/ui`. A fresh Coddy clone has
none of these, and a build with `ui` fails with «pattern all:chunks: no matching files found». So build the
panel in `external/ui` first (`npm ci`, then `npm run build`), and only then build the binary. The
`desktop` tag makes no sense without `ui`: the window shows that very panel.

**If npm does not work on Windows.** Sometimes `npm ci` dies with npm's own internal error — «Exit handler
never called!»: the packages unpack, `node_modules\.bin` stays empty, and the bundler `vite` is not found.
Then build the panel where npm works (Linux, WSL2, any build server) and copy the contents of
`external/ui` into the Coddy clone: it is ordinary HTML, JS and CSS, and it does not depend on the platform.

## How to install: four steps

You need two things: our layer and the Coddy version the layer was made for.

Step 1. Take the layer. It lives in the public repository <https://github.com/mrbp-20/M-G> — as a clone
or as an archive, whichever suits you. The folder can sit anywhere: `apply.sh` looks for `MANIFEST.tsv`
and `overlay/` beside itself, and the Coddy clone is passed with `--coddy`.

```bash
# as a clone (git required)
git clone --depth 1 https://github.com/mrbp-20/M-G.git M-G
cd M-G

# or as an archive, without git: download and unpack
curl -L -o M-G.zip https://github.com/mrbp-20/M-G/archive/refs/heads/main.zip
unzip M-G.zip && cd M-G-main
```

Every command below runs from the layer folder.

Step 2. Take the Coddy version the layer was made for:

```bash
git clone --depth 1 --branch 1.4.80 https://github.com/coddy-project/coddy-agent.git coddy-src
```

Step 3. Check compatibility without writing anything:

```bash
bash apply.sh --coddy coddy-src --check
```

Step 4. Apply the layer and build the binary:

```bash
bash apply.sh --coddy coddy-src --build
```

Steps 2–4 can be replaced by one command: it clones the right Coddy version itself, applies the layer
and builds the binary.

```bash
bash apply.sh --clone ~/coddy-src --build
```

### The same on Windows

First path, the built-in PowerShell (Windows 10 and 11), without WSL. The steps are the same and so are
the keys; beside `apply.sh` sit `apply.ps1` and the `apply.cmd` wrapper.

Step 1. Take the layer — from the same public repository:

```powershell
# as a clone (git required)
git clone --depth 1 https://github.com/mrbp-20/M-G.git C:\M-G
cd C:\M-G

# or as an archive, without git: download and unpack
Invoke-WebRequest -Uri https://github.com/mrbp-20/M-G/archive/refs/heads/main.zip -OutFile M-G.zip
Expand-Archive -Path M-G.zip -DestinationPath . ; cd M-G-main
```

If you cloned with git, PowerShell may print the progress in red with «NativeCommandError». It is not a
failure: `git clone` writes its progress to the error stream, and PowerShell reads that as an error. The
exit code is zero and the clone is there — check with `ls C:\M-G`.

Step 2. Take the Coddy version the layer was made for:

```powershell
git clone --depth 1 --branch 1.4.80 https://github.com/coddy-project/coddy-agent.git C:\coddy-src
```

Step 3. Check compatibility without writing anything:

```powershell
powershell -ExecutionPolicy Bypass -File .\apply.ps1 -Coddy C:\coddy-src -Check
```

Step 4. Apply the layer and build the binary:

```powershell
powershell -ExecutionPolicy Bypass -File .\apply.ps1 -Coddy C:\coddy-src -Build
```

Steps 2–4 in one command:

```powershell
powershell -ExecutionPolicy Bypass -File .\apply.ps1 -Clone C:\coddy-src -Build
```

Shorter still through the wrapper, when the script execution policy already allows it:

```bat
apply.cmd -Clone C:\coddy-src -Build
```

Second path, WSL2 (Ubuntu inside Windows): exactly the same bash commands as above work, with one
correction — keep the layer, the clone and the build in a Linux folder rather than on `/mnt/c`. On
`/mnt/c` the build is noticeably slower and file permissions break:

```bash
cd ~ && git clone --depth 1 https://github.com/mrbp-20/M-G.git M-G && cd M-G
bash apply.sh --clone ~/coddy-src --build
```

**The first build goes online and takes time.** Go fetches the toolchain (`go1.27.3`) and the
dependencies - several minutes and noticeable traffic. A network drop in the middle of a download does
not damage the overlay: the layer files are already in place and whatever was downloaded stays in the
module cache, so repeating the same command continues from there. What to do when it keeps breaking is
under "The build broke while downloading modules" in "Troubleshooting".

The ready binary is `coddy-src/build/coddy` on Linux and WSL2, and `C:\coddy-src\build\coddy.exe` on
Windows. Everything after that is the same: set `gateways.max` in `~/.coddy/config.yaml`, check it with
`./build/coddy serve --dry-run --test-config`, and run `./build/coddy serve`.

## Windows: keys and what success looks like

On Windows `apply.ps1` and the `apply.cmd` wrapper do what `apply.sh` does, and take the same keys —
`-Coddy`, `-Clone`, `-Check`, `-Build`, `-Tags`, `-Help`; `-Help` prints the usage. The commands
themselves are in the "How to install" section above. It runs on the built-in PowerShell 5.1 (Windows 10
and 11) and on PowerShell 7.

What has actually been tested, honestly. The installer has been run on a live PowerShell 5.1: the hash
check and the overlay worked on a fresh Coddy clone. The native Windows build (`apply.ps1 -Build`, that
is `go build` into `build\coddy.exe`) was run on a real Windows on 30.10.2046: the binary built and
answered `1.4.80-max-layer`, the first build fetching the `go1.27.3` toolchain and the dependencies. The
build in WSL2 has been run as well. If it does not go, that is the first thing to report - then the
layer is built in WSL2 and the ready `coddy.exe` is carried over.

What it prints on success.

The compatibility check — four lines, nothing written, exit code 0:

```
слой: 212 строки манифеста (с заголовком), база Coddy 1.4.80
клон: C:\coddy-src
сверка: все 211 файлов слоя совместимы с этим клоном
проверка пройдена (-Check: ничего не изменено)
```

Applying the layer adds how many files were replaced:

```
наложено файлов: 206

дальше:
  .\apply.ps1 -Coddy "C:\coddy-src" -Build   # или собрать вручную:
  go build -tags "http,scheduler,memory,cli,gateway.max,swarm" -o build\coddy.exe .\cmd\coddy\
```

The build — three lines, and the last one is the proof that the gateway is in the binary:

```
собираю: go build -tags "..." -ldflags "..." -o build\coddy.exe .\cmd\coddy\
готово: C:\coddy-src\build\coddy.exe
1.4.80-max-layer
```

If the Coddy version is a different one, the script stops before copying anything, changes nothing and
returns code 2:

```
СЛОЙ НЕ ПОДХОДИТ К ЭТОЙ ВЕРСИИ CODDY
  изменённых файлов не совпало: 7 из 206, отсутствует: 0
    internal/agent/react.go
    ...
Нужен Coddy 1.4.80 (коммит 284611676).
Проверьте версию:  git -C "C:\coddy-src" describe --tags --always
```

The lines are Russian because the installer speaks to the person in Russian; this page is their English
translation: "layer: 212 manifest rows (with the header), Coddy base 1.4.80", "clone: …", "check: all 211
files of the layer match this clone", "check passed (-Check: nothing was changed)", "files applied: 211",
"building", "done", and, on a mismatch, "THE LAYER DOES NOT FIT THIS CODDY VERSION".

## Running it again after an interruption

The first run may stop halfway: no Go, the network dropped, the window was closed. Repeating the same
command is expected - the installer looks at what is already done and continues:

- a directory passed to `--clone` / `-Clone` is no longer an obstacle: if it holds the right Coddy
  version, the work continues in it ("клон уже на месте... продолжаю с ним"); a different version gets
  a clear message and the command to fix it;
- files already in place and matching the layer are not copied again, so you end up with
  "наложено файлов: 0" and "уже были на месте (прошлый запуск): 206";
- a file damaged after the overlay is restored ("восстановлено после обрыва: N");
- `--check` / `-Check` on a finished tree answers "слой уже наложен полностью".

## What apply.sh does

1. **Checks the version.** For each of the 211 layer files it computes sha256 and compares it with the
   one recorded in `MANIFEST.tsv` as the Coddy 1.4.80 file. A mismatch means the layer is not applied at
   all: the script prints which files diverged and suggests the version to take.
2. **Copies** the `overlay/` files into the clone and, after each copy, compares sha256 with ours.
3. **Builds** on your `--build` key: `go build -tags "http,scheduler,memory,cli,gateway.max,swarm"`.

Useful keys: `--check` (check only), `--tags "..."` (your own tag set), `--help`.

Building by hand, without the script:

```bash
cd coddy-src
go build -tags "http,scheduler,memory,cli,gateway.max,swarm" -o build/coddy ./cmd/coddy/

# with the web interface (needs Node and npm)
make build TAGS="http,ui,scheduler,memory,cli,gateway,swarm"
```

## Modularity: the gateway is optional

Like every other Coddy gateway, MAX is switched on by a build tag. Without the tag its code is not in the
binary at all — a stub takes the adapter's place and answers honestly: "MAX is not built in".

| Build tags | What ends up in the binary |
|---|---|
| no `gateway*` tags | no gateway at all: the core, the HTTP server and the web interface |
| `gateway.telegram` | Telegram only |
| `gateway.max` | MAX only |
| `gateway.max,gateway.max.groups` | MAX with group chats; without the groups tag the gateway keeps to direct chats and reports a configured group once at startup, without stopping |
| `gateway.telegram,gateway.max` | exactly two: Telegram and MAX, without Pachca |
| `gateway` | all gateways: Telegram, MAX and Pachca |

## Two builds: with groups and without them

Group work is a build tag, not a setting. Without the tag the group code is not in the binary at all.

| Build | Tags | What it does |
|---|---|---|
| without groups | `gateway.max` | personal chats; in a group the bot stays silent and names the reason in the journal |
| with groups | `gateway.max,gateway.max.groups` | personal chats and the groups the configuration admits |

Building by hand, from the Coddy tree after the overlay:

```bash
# without groups
make build TAGS="http,ui,scheduler,memory,cli,gateway.max,swarm,browser"

# with groups
make build TAGS="http,ui,scheduler,memory,cli,gateway,gateway.max,swarm,browser,gateway.max.groups"
```

In the installer the tag set comes from `--tags` (`-Tags` in PowerShell): by default it builds the
variant without groups, and the one with groups is the same set plus `gateway.max.groups`.

Which one runs is visible two ways: the journal line `max: groups enabled=true|false` at start, and
the `/help` command in the chat, which names the build. If groups are not needed, their absence
breaks nothing: the gateway serves personal chats.

## Configuring config.yaml

The shortest entry - switch the gateway on and give it a token:

```yaml
gateways:
  max:
    enable: true
    ca_file: /etc/ssl/mincifry-root.crt   # the MinCifry root certificate, see above
    admins: [12345]                       # your MAX user ids
```

The token comes from `MAX_BOT_TOKEN` in the environment or in `~/.coddy/.env`, so the file need not
hold it. The full entry:

```yaml
gateways:
  max:
    enable: true
    token: ""                      # empty: MAX_BOT_TOKEN from the environment or ~/.coddy/.env
    proxy: ""                      # inherit (default), none, or an http(s)/socks5(h) address
    ca_file: /etc/ssl/mincifry-root.crt
    poll_interval_seconds: 1       # 1..60, pause between polls
    poll_timeout_seconds: 30       # 1..60, how long one poll is held open
    admins: [12345]
    default_access: all            # all | admins | group:<name>
    default_isolation: individual  # individual | shared | admin
    user_groups:
      - name: devs
        user_ids: [12345, 67890]
    chats:
      - chat_id: 334
        isolation: shared
        access: group:devs
```

`default_access` decides who may talk to the bot at all; `default_isolation` decides whether a group
gives everybody their own conversation, one for all or one for admins only; a `chats[]` entry
overrides both for one chat. A personal chat always has its own conversation.

Groups (only in a build with the `gateway.max.groups` tag) need both an access level and an absolute
path:

```yaml
gateways:
  max:
    chats:
      - chat_id: -1000000000001
        workspace: /srv/max-groups/podborka   # absolute path, required
        access: group:testers                 # admins, all or group:<name>, required
        isolation: individual                 # optional
```

What matters before the first group:

- you create the directory, the bot never does; without it the group stays silent;
- without a path or without access the group does not work, and the entry is named once at start:
  as an error in the journal and as a letter to the admins;
- a group the configuration does not name gets no answer: the reason is written once per chat;
- a non-admin works inside the group directory only - reading, search, file listing, no shell; a
  refusal is named in the journal as `max: refusal to a non-admin`;
- the group number arrives by letter when the bot is added, and the journal names it too;
- two groups may share one directory: that is the administrator's decision.

The same settings are on the **Gateways** tab of the web interface.

## After the overlay

The gateway's description is `docs/surfaces/max.md` (and the Russian version `docs/ru/surfaces/max.md`):
settings, behaviour, a live configuration example. The product README of Coddy in the clone is replaced
by ours as well — it carries the requirements, the modularity table, the root certificate and the
troubleshooting.

The short version of starting it:

```yaml
gateways:
  max:
    enable: true
    ca_file: "/home/<user>/.coddy/mincifry-root.crt"
    admins: [<your MAX id>]
```

```bash
./build/coddy serve --dry-run --test-config -config ~/.coddy/config.yaml   # checks the token
./build/coddy serve                                                       # runs
```

## The first run after the build

The Coddy configuration is one file, `config.yaml`, in the Coddy home directory. That home is
`%USERPROFILE%` on Windows and `$HOME` elsewhere, plus `.coddy`:

| System | Configuration | Token file |
|---|---|---|
| Windows | `C:\Users\<name>\.coddy\config.yaml` | `C:\Users\<name>\.coddy\.env` |
| Linux | `/home/<name>/.coddy/config.yaml` | `/home/<name>/.coddy/.env` |
| WSL2 | `/home/<name>/.coddy/config.yaml` - in the Linux folder, not on `/mnt/c` | `/home/<name>/.coddy/.env` |

Another place is set with `-home <dir>` or `CODDY_HOME`; another file with `-config <path>`
or `CODDY_CONFIG`. The `.env` file is read first, but values from the environment win over it.

In order:

1. Take the sample of every key from the Coddy clone - `config.example.yaml` - and put it in place as
   `config.yaml` in the home directory:

   ```powershell
   New-Item -ItemType Directory -Force "$env:USERPROFILE\.coddy" | Out-Null
   Copy-Item C:\coddy-src\config.example.yaml "$env:USERPROFILE\.coddy\config.yaml"
   ```

   ```bash
   mkdir -p ~/.coddy && cp ~/coddy-src/config.example.yaml ~/.coddy/config.yaml
   ```

2. Fill in the models: the `providers` and `models` sections - without them the agent has nothing to
   answer with.
3. Turn the MAX gateway on in `config.yaml` (every key is described in `docs/surfaces/max.md` in the
   clone):

   ```yaml
   gateways:
     max:
       enable: true
       ca_file: "C:/Users/<name>/.coddy/mincifry-root.crt"
       admins: [<your MAX id>]
   ```

4. Put two files beside it: the MinCifry root certificate (`mincifry-root.crt`) and `.env` with the bot
   token (`MAX_BOT_TOKEN=...`). The token may also go straight into `gateways.max.token`, but `.env` is
   more convenient.
5. Check before starting, without bringing anything up:

   ```powershell
   C:\coddy-src\build\coddy.exe serve --dry-run --test-config
   ```

6. Start it:

   ```powershell
   C:\coddy-src\build\coddy.exe serve -cwd=C:\coddy-work
   ```

   The first line of the output names the address for the browser (`http://127.0.0.1:12345` by
   default); the port changes with `-P`, the address with `-H`.
   If 12345 is already taken — on Windows the WSL port forwarding holds it — the second copy needs a port
   of its own: `-P 12346` when starting it, and the same `port` in the `httpserver` section of the config.
7. The sign that the MAX gateway is up is the line `max bot connected` in the output and in the log.
   After it, write to the bot in a private chat and it answers.

Without a configuration file `serve` still starts, but `--test-config` says "config file not found" right
away - that is the hint that the file is due. For permanent work there is `-daemon`: the process goes to
the background and restarts itself if it dies.

And the main thing about the build: the tags decide what comes up. The set
`http,scheduler,memory,cli,gateway.max,swarm` gives the MAX gateway only; built without `gateway.max`,
the bot does not come up even with a correct `config.yaml`.

## Updating

One command for what is otherwise done by hand. `update.sh` (Unix) and `update.ps1` with the
`update.cmd` wrapper (Windows) sit beside this file. They ask the Coddy repository for its newest tag,
the layer repository for its newest commit, and compare the published release with the one in hand:

```sh
bash update.sh --check      # check: ask both repositories and download the layer itself to read its
                            # release; builds nothing, installs nothing, leaves the service alone
bash update.sh --apply      # download and build, leave the service alone
bash update.sh --install    # download, build, install, restart
```

A release is identified by content, not by a number: the `RELEASE` file lists the sha256 of every
published file, which is how the script tells whether what is published is newer. A commit hash cannot
do this job - it cannot live inside the commit it names. Two things are kept apart: `MANIFEST.tsv` binds
the replaced files to one Coddy version, while `RELEASE` says which package release you hold, and
therefore notices a change to a root script too.

On Windows the same: `update.cmd -Check`, `-Apply`, `-Install`; `-Dir` picks the clone folder, `-BinDir`
where the binary goes, `-StartScript` what restarts it.

Two refusals are built in on purpose. When Coddy has a tag newer than `BASE_TAG`, the script stops with
exit code 3 and says a new layer is needed: it will not apply a layer to a version it was not built for,
the hash check would refuse anyway, and it is better to hear that at once. And a restart happens only
with `--install` / `-Install` - the other two keys never touch a running service.

- **A new Coddy is out.** This layer will not fit it: `apply.sh` refuses to apply it and names the files
  that diverged. You need a layer built for the new version (in `VERSION` its `BASE_TAG` will differ).
- **A new layer is out.** It is applied over the same Coddy version: `--apply` builds it, `--install`
  builds, installs and restarts.

## Troubleshooting

- **"THE LAYER DOES NOT FIT THIS CODDY VERSION".** The clone is not 1.4.80. Check it with
  `git -C coddy-src describe --tags --always`.
- **`go: not found`.** Go is not in `PATH`: `export PATH=$PATH:/usr/local/go/bin`.
- **`x509: certificate signed by unknown authority`.** `ca_file` with the MinCifry root is not set.
- **The build broke while downloading modules.** The output holds `wsarecv: An existing connection was
  forcibly closed by the remote host` or `connection reset by peer`: the network, a VPN or an antivirus
  with TLS inspection cut the transfer. This is not the layer and not a broken install - whatever was
  downloaded stays in the cache, so first simply repeat the same command. If it breaks again, download
  the modules on their own: `for i in 1 2 3 4 5 6; do go mod download && break; sleep 5; done` in bash,
  `1..6 | ForEach-Object { go mod download; if ($LASTEXITCODE -eq 0) { break } }` in PowerShell, then
  run `--build` / `-Build` again. If that does not help, take another route: `GOPROXY=direct`
  (`$env:GOPROXY = 'direct'` in PowerShell) goes to the original sources on GitHub; a mirror such as
  `https://goproxy.io,direct` also works, but it is a third-party service. To see who breaks the
  connection, use a plain `curl -I` on an archive address: if curl breaks the same way, the network or
  the antivirus is at fault, not Go.
- **The interface does not build.** Node/npm is missing or older than 22; build without the interface by
  leaving out the `ui` tag.
- **The bot answers in a private chat but stays silent in a group.** Look at `default_access` and `chats`
  in the configuration.

## License and authors

MIT. Coddy — `Copyright (c) 2046 Pavel Rykov`.
Max-Gate-Coddy — `Copyright (c) 2046 Versta-AI-Coder and Vladimir A.G.`

The `LICENSE` file itself carries only these two copyright lines, in the standard shape: that is
what lets GitHub recognise the licence as MIT instead of an unknown one. The scope of the layer
(the MAX gateway in `external/gateway/max`, the hooks it needs in the shared files and the
documentation) is described here rather than in the licence, because any explanatory sentence
inside the header defeats the recogniser.

`LICENSE` sits in two places: the package root and inside `overlay/LICENSE`. The text is the same. The
root one is the licence of the package itself; the inner one replaces `LICENSE` in the Coddy tree when
the layer is applied, so the built product carries the same authorship line. Change one, change the
other, or they drift apart.
