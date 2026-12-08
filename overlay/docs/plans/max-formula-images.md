# Plan: formulas as pictures in the MAX gateway

*Written 07.12.2026 in the operations session, from a live prototype rather than from reasoning
alone. Nothing here is implemented. The prototype below was run and its result was delivered to a
live MAX chat, so the mechanism is proven — the work left is wiring it into the gateway.*

**Status: proposal, awaiting the Max-Gate session.** Code, tests and commits belong there.

## Goal

When an answer contains math, the MAX chat currently receives the LaTeX source as plain text:
`$$I \propto \frac{1}{\lambda^4}$$`. Teach the gateway to **render each formula to an image and
attach it**, keeping the surrounding text as text, so the chat shows a typeset formula instead of
source.

**Out of scope:** PDF/document attachments (done, see `send-documents.md`), images the agent
produces itself, and any change to the model prompt.

## Why it is needed

The web UI typesets formulas; MAX does not. From Coddy's own documentation
(`surfaces/web-ui#diagrams-and-formulas`), verbatim: «Веб-интерфейс и Telegram Mini App их
рисуют, а консоль, клиенты ACP и **боты мессенджеров оставляют текст**».

So the gap is not "Coddy versus Strata" — it is **web UI versus messenger channels inside Coddy**.

## What was measured (live, 07.12.2026)

**How the model writes formulas.** All 21 answers of the Qwen4-under-Strata run were parsed:

| What | Count |
|---|---|
| Display blocks `$$…$$` | 12 |
| Inline `$…$` | 20 |
| LaTeX commands **outside** math delimiters | **0** |

Commands used: `\frac` (8), `\cdot` (4), `\boxed` (3), `\mid` (3), `\quad` (3), `\text` (3),
`\lambda` (3), `\propto` (2), `\times`, `\bmod`, `\gcd`. All standard KaTeX.

**The model already emits correct delimiters**, so the gateway does not need to guess where a
formula starts. It needs to split, render, and re-attach.

**KaTeX is already in this repository:**

```
external/ui/node_modules/katex/dist    version 0.19.0, 3.1 MB with 60 font files
```

No CDN, no new dependency, no network at render time.

**The prototype ran and was delivered.** A page with four real formulas taken from the answers
(`S = \frac{10\,100}{2} = \boxed{5050}`, `2 \mid (n-1)n(n+1) \quad \text{и} \quad 3 \mid …`,
`I \propto \frac{1}{\lambda^4}`, `H = \frac{v_0^2}{2g} = … = \boxed{20 \text{ м}}`) was rendered
by headless Edge to a 1040×548 PNG, 40 657 bytes, and sent to a live MAX chat as an `image`
attachment — `mid.000000001cef5ad001a2504fbe13469f`, attempts 1.

Everything rendered correctly, including the hard cases: `\boxed`, Cyrillic inside `\text{}`, and
`\propto`. Prototype files: `C:\Coddy\katex-probe\formuly.html`, `formuly.png`, plus a copy of the
KaTeX `dist`.

## Recipe (verified end to end)

1. **Find formulas** in the outgoing text with the **same delimiter rules the web UI uses** —
   `ui/markdown/mathDelimiters.ts`: `$…$` and `\(…\)` inline, `$$…$$`, `\[…\]` and a `math` fence
   display. Keep the Pandoc dollar rule (no space just inside the dollars, no letter or digit
   touching from outside, not `${NAME}`) so `it costs $5 and $10` and `${CODDY_HOME}` stay text.
   Do not re-invent this: importing the same rule keeps web and MAX consistent.
2. **Render** each formula: KaTeX `renderToString` into a minimal page with `katex.min.css`, then a
   screenshot by a headless browser at scale 2 for phone readability, white or transparent
   background. The prototype used Edge:
   `msedge.exe --headless=new --disable-gpu --no-sandbox --hide-scrollbars --window-size=W,H --virtual-time-budget=6000 --screenshot=out.png page.html`
3. **Cache** by `sha256(tex + katex version + scale + background)`. The same formula across
   answers renders once; the second `I \propto 1/\lambda^4` costs nothing.
4. **Replace** in the outgoing message: text stays text, each formula becomes an image. The order
   of parts must be preserved.
5. **Send** through the existing image path (`UploadImage` + `attachments[{type:image,…}]`), which
   already works — see `client.go` / `sender.go`.

## Four defects to handle, and how

| Defect | Why it bites | Mitigation |
|---|---|---|
| **Many formulas in one answer** | one math answer carried **12** display blocks | check the MAX limit on attachments per message (**not measured**); then either send them in order or stitch one tall image per message |
| **Mixed text and formula** | «Интенсивность рассеяния…» is text, the formula after it is a picture | split into ordered parts; keep numbering so the reader can follow |
| **Render cost** | ≈1 s per render including browser start | keep the browser warm, or reuse one process; cache makes repeats free |
| **4000-rune split** | a cut inside `$$…$$` ruins both halves | make the splitter **formula-aware**: never cut inside a formula; move the boundary to just before or after it |

## Open questions (nobody measured these yet)

- How many attachments a single MAX message may carry.
- Whether MAX downscales a tall formula image; probe with a multi-line formula.
- Where the renderer lives. Edge is installed on **this** Windows host only; the gateway runs in
  WSL2 and would have to call it across the boundary. On another host one either installs Chromium
  or renders server-side. KaTeX needs JavaScript, so a pure-Go renderer is not a drop-in.

## What not to do

- **Do not strip LaTeX from the text** as a "fix" — the web UI needs it, and it is the same answer
  that goes to both surfaces.
- **Do not change the prompt** to avoid math: one model serves all surfaces, and the web UI wants
  formulas.
- **Do not pull KaTeX from a CDN** — it is already in the repository, pinned at 0.19.0.
- **Do not render inline formulas one by one inside a sentence** without testing: an inline formula
  is a few characters tall, and an image in the middle of a line may look worse than `$1/\lambda^4$`.
  A reasonable first cut is: **display formulas become pictures, inline ones stay text**.

## Suggested first cut

Smallest change that delivers the value:

1. Only **display** formulas (`$$…$$`, `\[…\]`, `math` fence`) become images; inline stays text.
2. One renderer process, cached by hash, scale 2.
3. MAX only — Telegram keeps text (its client has no image-from-bot formatting worth the trouble;
   decide separately).
4. A flag in config, off by default, so the behaviour is reversible.

## Reproduction of the prototype

```
cp -r external/ui/node_modules/katex/dist C:/Coddy/katex-probe/
# page: four <div data-tex="…"> plus katex.min.js, render with katex.render(..., {displayMode:true})
"/mnt/c/Program Files (x86)/Microsoft/Edge/Application/msedge.exe" --headless=new --disable-gpu \
  --no-sandbox --hide-scrollbars --window-size=1040,548 --virtual-time-budget=6000 \
  --screenshot='C:\Coddy\katex-probe\formuly.png' 'C:\Coddy\katex-probe\formuly.html'
python3 ~/coddy/work/schemas/max-send-image.py C:/Coddy/katex-probe/formuly.png "…"
```

## Where the source data lives

- The 21 answers with formulas: `~/coddy/work/qwen4-strata-test/results.jsonl`
- Full test report: `~/coddy/work/qwen4-strata-test/otchet-qwen4-strata-2026-12-07.md`
- Memory note: `~/coddy/work/memory/qwen4-strata-zamer-2026-12-07.md`

## Decision, 07.12.2026: not to build it

Reviewed in the Max-Gate session the same day. The prototype is honest and the measurements are right; the
answer is still no. **Status: declined. Nobody is waiting for this.**

### What changes between the prototype and the gateway

| The plan says | What it is in the product |
|---|---|
| «KaTeX is already in this repository» | KaTeX sits in `external/ui/node_modules/katex/dist` (0.19.0, 3.1 MB, 83 files, 60 of them fonts). `.gitignore:53` excludes `node_modules`, and `scripts/rebuild-layer.sh:34` keeps the whole `ui` directory out of the layer (`':(exclude)ui'`). A clone, the published package and any other machine have no KaTeX at all: shipping it means 3.1 MB and 83 third-party files inside the layer — a separate decision about what the layer is allowed to carry. |
| Render with a headless browser | Edge exists on the Windows side of this one host (`/mnt/c/Program Files (x86)/Microsoft/Edge/Application/msedge.exe`), and the gateway runs in WSL2, so it would reach across the boundary. The Debian box has no browser, and putting one there is its owner's call. KaTeX needs JavaScript, so there is no pure-Go drop-in. |
| 12 display blocks in one answer | This gateway sends one attachment per message. Without stitching, a math answer becomes twelve pictures in a row. |

### Three defects the plan did not cover

- **The parked answers keep text only** (`external/gateway/max/outbox.go`): a network blip returns the answer without its formulas.
- **The watcher posts text only** (`external/gateway/max/chatwatch.go`): one and the same answer would look different depending on where the turn was started — a browser turn as LaTeX source, a MAX turn as pictures.
- **A formula in a picture cannot be copied as text**, and copying it is what a person solving a problem usually wants. The source in the message is a feature, not a defect.

### The path taken instead

MAX is not the main channel of this gateway, and a formula as a picture is a rare want, not a background
behaviour. A person who wants one asks for it in the chat: the answer already carries the LaTeX source, and
rendering it on request is a separate act that costs the gateway nothing — no browser in the dependencies, no
third-party assets in the layer, no change to how a turn is delivered. Asking again is cheaper than carrying
a renderer.

Live proof, 07.12.2026: four formulas of one answer (Rayleigh's law, the sum 1…100, the height of a throw,
divisibility) were rendered by KaTeX + headless Edge at scale 2, cropped with Pillow to 1976×1114
(108 623 bytes) and sent into the live chat as an image attachment — `mid.000000001cef5ad001a250c4fff65de3`,
one attempt. Files: `C:\Coddy\katex-probe\moi-formuly.html`, `moi-formuly.png`, and
`~/coddy/work/formuly-07-12.png`.

### If somebody builds it anyway

The recipe above is still the way to do it, and the plan's own "what not to do" list still holds. What stays
unmeasured is exactly what the plan named: how many attachments one MAX message carries, whether MAX
downscales a tall image, and where a renderer lives on a machine with no browser. Start by measuring those
three — and by answering what the layer is allowed to carry.
