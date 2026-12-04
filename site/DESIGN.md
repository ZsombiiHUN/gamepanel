---
version: alpha
name: GamePanel
description: "A warm-graphite marketing site that looks like the product it sells. The ground is #0b0b0a, a near-black tinted toward warm stone (OKLCH hue ~95, chroma under 0.006) rather than the cool blue-black most dev tools use. Light warm-paper text (#f2f1ed) carries headings and body. There is no brand hue: the primary button is the text colour turned into a slab, and colour is kept for server state only (green running, amber starting/high usage, red crashed). Type is Mona Sans for everything (headings slightly expanded), Geist Mono for ports, commands and console lines. Pages lead with real product screenshots in the matching theme, framed like the app's own panels."

colors:
  # Ground and surfaces: same values as the app (web/src/index.css), so screenshots sit flush.
  canvas: "#0b0b0a"          # page ground; the app's sidebar
  surface-1: "#121211"       # panels, screenshot frames, cards
  surface-2: "#171716"       # raised panel, hovered card
  surface-3: "#1c1c1a"       # chips, table heads, secondary buttons
  well: "#0d0d0c"            # code blocks and the console
  hairline: "#242422"        # 1px borders and dividers
  hairline-strong: "#2f2f2c" # input borders, hovered borders
  # Text
  ink: "#f2f1ed"             # headings, body, primary-button fill
  ink-muted: "#c4c2bb"       # lead paragraphs, nav links
  ink-subtle: "#aaa8a1"      # secondary text, captions, footer links
  ink-faint: "#8e8c86"       # 18px+ or non-essential only (APCA Lc 40)
  # Action: the accent is the ink itself
  primary: "#f2f1ed"
  primary-hover: "#ffffff"
  on-primary: "#121211"
  focus: "#e4e2dc"
  # State, the only chroma on the page
  run: "#5cc98a"
  run-text: "#7bdb9c"
  run-bg: "rgb(92 201 138 / 0.12)"
  warn: "#e5a64a"
  warn-bg: "rgb(229 166 74 / 0.12)"
  bad: "#ef6b5b"
  bad-bg: "rgb(239 107 91 / 0.12)"
  # Light theme (same roles; the app ships both)
  light-canvas: "#f7f6f3"
  light-surface-1: "#ffffff"
  light-surface-3: "#efeee9"
  light-hairline: "#e7e5df"
  light-ink: "#171716"
  light-ink-muted: "#3d3c39"
  light-ink-subtle: "#55534e"
  light-run: "#067647"
  light-warn: "#8a4b00"
  light-bad: "#b42318"

typography:
  display-xl: { fontFamily: Mona Sans, fontStretch: 112%, fontSize: 64px, fontWeight: 700, lineHeight: 1.04, letterSpacing: -2.2px }
  display-lg: { fontFamily: Mona Sans, fontStretch: 112%, fontSize: 44px, fontWeight: 700, lineHeight: 1.08, letterSpacing: -1.3px }
  headline:   { fontFamily: Mona Sans, fontStretch: 106%, fontSize: 28px, fontWeight: 600, lineHeight: 1.2,  letterSpacing: -0.6px }
  card-title: { fontFamily: Mona Sans, fontStretch: 106%, fontSize: 18px, fontWeight: 600, lineHeight: 1.3,  letterSpacing: -0.2px }
  body-lg:    { fontFamily: Mona Sans, fontSize: 18px, fontWeight: 400, lineHeight: 1.55, letterSpacing: -0.1px }
  body:       { fontFamily: Mona Sans, fontSize: 16px, fontWeight: 400, lineHeight: 1.6,  letterSpacing: 0 }
  body-sm:    { fontFamily: Mona Sans, fontSize: 14px, fontWeight: 400, lineHeight: 1.55, letterSpacing: 0 }
  button:     { fontFamily: Mona Sans, fontSize: 14px, fontWeight: 500, lineHeight: 1.2,  letterSpacing: 0 }
  mono:       { fontFamily: Geist Mono, fontSize: 14px, fontWeight: 400, lineHeight: 1.6, letterSpacing: 0 }

rounded: { xs: 4px, sm: 6px, md: 8px, lg: 12px, xl: 16px, pill: 9999px }

spacing: { xxs: 4px, xs: 8px, sm: 12px, md: 16px, lg: 24px, xl: 32px, xxl: 48px, section: 112px }

components:
  button-primary:   { backgroundColor: "{colors.primary}", textColor: "{colors.on-primary}", typography: "{typography.button}", rounded: "{rounded.md}", padding: 10px 16px }
  button-secondary: { backgroundColor: "{colors.surface-3}", textColor: "{colors.ink}", typography: "{typography.button}", rounded: "{rounded.md}", padding: 10px 16px, border: "1px {colors.hairline-strong}" }
  install-command:  { backgroundColor: "{colors.well}", textColor: "{colors.ink}", typography: "{typography.mono}", rounded: "{rounded.md}", padding: 12px 14px, border: "1px {colors.hairline}" }
  screenshot-frame: { backgroundColor: "{colors.surface-1}", rounded: "{rounded.xl}", padding: 0, border: "1px {colors.hairline}" }
  feature-row:      { backgroundColor: "{colors.canvas}", textColor: "{colors.ink-subtle}", typography: "{typography.body-sm}", padding: 20px 0, border-top: "1px {colors.hairline}" }
  state-pill:       { backgroundColor: "{colors.run-bg}", textColor: "{colors.run-text}", typography: "{typography.body-sm}", rounded: "{rounded.pill}", padding: 2px 10px }
  top-nav:          { backgroundColor: "{colors.canvas}", textColor: "{colors.ink-muted}", typography: "{typography.body-sm}", height: 60px }
  footer:           { backgroundColor: "{colors.canvas}", textColor: "{colors.ink-subtle}", typography: "{typography.body-sm}", padding: 64px 0 }
---

## Overview

GamePanel is a self-hosted game server panel: one Go binary, one SQLite file, a daemon per machine. The audience runs servers themselves: Minecraft network owners, small hosts and Pterodactyl admins. They judge a panel by its screenshots, its install command and its security notes, not by illustrations.

So the marketing site borrows everything from the app. The ground, surfaces, hairlines, type and state colours are the app's own tokens (`web/src/index.css`), so a screenshot dropped on the page looks like a window into the product rather than a picture pasted on a different site.

**Key characteristics**
- Warm graphite, not blue-black. Every neutral leans toward stone (OKLCH hue ~95, chroma 0.003–0.006).
- No brand hue. The primary button is the ink colour as a solid slab, the way the app has no accent.
- Colour means state. Green is a running server, amber is starting or near a limit, red is crashed. Nothing decorative is green.
- Real screenshots carry the page, in dark or light to match the viewer's theme.
- Mono is for things you would type or read in a terminal: the install command, ports, console lines, file paths.

## Colors

### Why these darks (research summary)

- **Not pure black.** Material and Apple both keep surfaces off #000; pure black makes light text halo and hides elevation. Our ground is #0b0b0a (L ≈ 0.15 in OKLCH), dark enough to feel like a terminal and still lighter than the screen bezel.
- **Elevation by lighter surfaces, not shadows.** Shadows barely show on dark grounds, so each raised layer gets a slightly lighter surface: canvas #0b0b0a → surface-1 #121211 → surface-2 #171716 → surface-3 #1c1c1a. Hairlines (#242422, #2f2f2c) separate layers that are too close in value.
- **Tinted, not neutral, grey.** A grey tinted at very low chroma reads as chosen rather than default. Most developer sites tint cool (Linear #010102, Raycast #07080a). GamePanel tints warm, matching the app and setting it apart from the sea of blue-black dev tools.
- **Desaturated state colours.** Fully saturated hues vibrate on dark grounds. Run green #5cc98a, warn #e5a64a and bad #ef6b5b are mid-chroma and lightened for dark; the light theme uses deeper versions (#067647, #8a4b00, #b42318).
- **Check APCA as well as WCAG.** WCAG 2 overstates contrast on dark grounds. ink-faint passes WCAG (5.9:1) but reaches only APCA Lc 40, so it is for 18px+ or non-essential text only.

### Contrast (text on canvas · surface-1 · surface-3), WCAG ratio / APCA Lc

| Token | Hex | canvas | surface-1 | surface-3 | Use |
|---|---|---|---|---|---|
| ink | #f2f1ed | 17.4 / 98 | 16.6 / 98 | 15.1 / 97 | headings, body |
| ink-muted | #c4c2bb | 11.1 / 70 | 10.5 / 69 | 9.6 / 68 | lead text, nav |
| ink-subtle | #aaa8a1 | 8.3 / 55 | 7.9 / 55 | 7.2 / 54 | captions, footer, table text |
| ink-faint | #8e8c86 | 5.9 / 40 | 5.6 / 40 | 5.1 / 39 | large or non-essential only |
| run | #5cc98a | 9.5 / 62 | 9.1 / 62 | 8.3 / 61 | running state |
| warn | #e5a64a | 9.3 / 61 | 8.8 / 60 | 8.0 / 59 | starting, high usage |
| bad | #ef6b5b | 6.5 / 45 | 6.2 / 45 | 5.6 / 44 | crashed, errors (with an icon or a word) |

The primary button (#121211 on #f2f1ed) is 16.6:1 / Lc 97.

### Light theme

The app follows the system theme, so the site does too. The light theme keeps every role: canvas #f7f6f3, panels #ffffff, ink #171716, muted #3d3c39, subtle #55534e (7.1:1 / Lc 81), hairline #e7e5df. State colours deepen to #067647 / #8a4b00 / #b42318. The console and code blocks stay dark in both themes, as in the app.

## Typography

- **Mona Sans** (variable, Google Fonts) for everything. Its width axis sets the voice: h1/h2 at 700 and 112% width, h3 at 600 and 106%, body and small text at 400 and 100%, buttons 500. Geist (the app's face) was dropped on the site because it read as the default dev-tool look. Display tracking runs negative (-2.2px at 64px), body sits at 0.
- **Geist Mono** for the install command, ports (`25565`), file paths, cron expressions and console lines. Never for eyebrows or labels.
- Four working sizes on a page: display, headline, body, small. Nothing under 13px.
- Sentence case everywhere, including buttons and nav.

## Layout

- Content width 1200px, side gutter max(5vw, 16px). Sections separated by 112px and a hairline, not by alternating colour bands.
- The hero is centred copy plus the install command, then a screenshot that peeks above the fold: it rises in once on load, starts tilted back (rotateX 18°, scale .92) and flattens as the page scrolls (CSS `animation-timeline: view()`, static where unsupported or with reduced motion). Its bottom fades into the page so the first screen invites a scroll.
- Features are written like the README: a short bold claim, then the plain fact. Lay them out as rows with a hairline above, two or three columns wide, not as icon cards.
- Every feature section that has a screen gets that screenshot beside it.

## Elevation & depth

| Level | Treatment | Use |
|---|---|---|
| 0 | canvas, no border | page, nav, footer |
| 1 | surface-1 + 1px hairline | screenshot frames, comparison table, code |
| 2 | surface-2 + 1px hairline-strong | hover |
| focus | 2px outline in focus #e4e2dc, offset 2px | every interactive element |

One shadow is allowed: under the hero screenshot, `0 30px 80px -20px rgb(0 0 0 / .6)`. No glows, gradients or spotlight cards.

## Shapes

8px for buttons and inputs, 12px for panels, 16px for screenshot frames, pills only for state badges.

## Components

- **Install command**: mono on `well`, `$` prompt in ink-faint, a Copy button on the right that turns into "Copied". It is the most important thing on the page after the headline.
- **State pill**: dot plus word ("Running", "Starting", "Crashed"), never the dot alone.
- **Screenshot frame**: 16px radius, 1px hairline, image swapped between `-dark` and `-light` with `prefers-color-scheme` / `data-theme`.
- **Comparison table**: rows of plain facts against Pterodactyl, with "behind" rows included. Honesty is part of the brand.

## Do's and don'ts

**Do**
- Use the app's exact tokens; update this file when `web/src/index.css` changes.
- Show the real product. Retake screenshots with `web/scripts/docs-screenshots.mjs`.
- Say where GamePanel is behind (pre-alpha, no production use yet).
- Keep green for running servers.

**Don't**
- Add a brand hue, gradient, neon or glow.
- Use cool blue-black (#0a0a0f-style) grounds; they clash with the warm app screenshots.
- Use mono or tracked capitals as eyebrows.
- Invent users, testimonials, download counts or uptime numbers.
- Use ink-faint for body text.

## Responsive behaviour

| Width | Change |
|---|---|
| ≥1024px | hero screenshot full content width; feature rows 3-up; screenshot beside text |
| 720–1023px | feature rows 2-up; screenshots stack under their text |
| <600px | one column; nav collapses to logo + GitHub + Install; install command wraps (`overflow-wrap:anywhere`) |

Touch targets are at least 44px. Screenshots keep their 16:10 aspect and never crop.

## Iteration guide

1. Start any new section by deciding which real screen it shows.
2. Pull colours only from the `colors:` block; never add a hex inline.
3. Check new text colours with both WCAG and APCA (target Lc 60 body, Lc 45 large).
4. Run `npx @google/design.md lint DESIGN.md` after edits.
