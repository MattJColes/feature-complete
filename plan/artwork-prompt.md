# Prompt: Create feature-complete's Artwork

Done: the artwork landed in
[MattJColes/feature-complete#2](https://github.com/MattJColes/feature-complete/pull/2).
Kept as the brief for any future brand work.

Hand this to an agent (or designer) to make the brand assets. Finished files
go at these exact paths, so they drop in without code changes.

---

You are making the visual identity for **feature-complete**, an open-source
developer tool. Repo: <https://github.com/MattJColes/feature-complete>. Docs:
<https://feature-complete.coles.codes/>. Licence: MIT. Work in a branch of
that repo and open a pull request with the files below.

## What the Product Is

feature-complete proves a pull request works by running it. It boots the app
in a sandbox, drives the UI and API against each acceptance criterion, and
posts a verdict with photos, videos and data as proof. Verdicts are
`verified`, `partially verified`, `failed`, `not runnable` and `not
applicable`.

It is the runtime sibling of **lgtmaybe**, an AI code reviewer by the same
author. lgtmaybe reads the diff; feature-complete runs it. The two should look
like a family, but never be confused.

## The Family Look (Study First)

Open lgtmaybe's assets before drawing anything:
<https://github.com/MattJColes/lgtmaybe/tree/main/docs/assets>.

- `logo.svg`: a 256x256 viewBox mark. Navy code brackets (`#07283b`, stroke
  16, round caps and joins) around a green check (`#079660`) and an amber
  question mark. Pure strokes, no fills, no gradients, no text.
- `logo-light.svg`: the same mark with light brackets for the dark header bar.
- `docs/stylesheets/extra.css`: the site palette, slate `#2f3b45` with mint
  `#54d090`, and a deepened mint `#157a4b` for links on white.

Keep the stroke weight, round caps, 256 viewBox and flat style. Change the
metaphor and the accent colour.

## Concept Direction

The idea to carry is "shown working, with proof". Give three rough concepts
first, then finish the one picked. Starting points:

1. Code brackets around a **play triangle** whose tip becomes a check: run it,
   then it is verified.
2. Code brackets around a **camera viewfinder** (four corner ticks) framing a
   check: evidence captured.
3. A **check inside a film-strip frame** between brackets: video proof.

Avoid: robots, shields, magnifying glasses, bugs, padlocks, rockets, and any
mark that reads as a generic "success" icon. Avoid lgtmaybe's question mark;
feature-complete is the tool that answers it.

Accent colour: pick one that sits beside lgtmaybe's mint without matching it,
and clears WCAG AA contrast (4.5:1) on white for link text in a deepened form.
A teal or blue-violet is a reasonable start. State the hex values you chose and
their measured contrast ratios.

## Files to Deliver

All under `docs/assets/` unless noted. Replace the placeholders that are
already there; keep the names exactly.

| File | Size | Notes |
|---|---|---|
| `logo.svg` | 256x256 viewBox | Primary mark, dark strokes, transparent background, `<title>` with a plain description |
| `logo-light.svg` | 256x256 viewBox | Same mark for the dark header bar (light strokes) |
| `favicon.ico` | 16, 32, 48, 64 | Multi-size ICO, simplified if the full mark muddies at 16 |
| `favicon-16.png`, `favicon-32.png` | 16x16, 32x32 | Pixel-hinted |
| `apple-touch-icon.png` | 180x180 | Opaque background, mark centred with padding |
| `og-card.png` | 1200x630 | Open Graph card: mark, "feature-complete", the line "Proves a pull request works by running it." Text must stay legible at 600px wide |
| `readme-header.png` | about 1672x941 | README banner, same content as the card with room to breathe |
| `marketplace/logo.png` | 512x512 | GitHub Marketplace icon, opaque background |
| `report-screenshot.png` | 1600x1000 | Placeholder until a real `report.html` screenshot exists; mock the evidence viewer (criteria table, a video thumbnail, a base vs head pair) |
| `report-preview.gif` | under 5 MB | Placeholder short loop for the homepage "video preview" slot |

Also update `docs/stylesheets/extra.css` with the chosen palette for both the
light (`default`) and dark (`slate`) schemes, mirroring lgtmaybe's variable
names. Keep the comment at the top naming the colours and where they come
from.

## Rules

- SVGs hand-tuned: no embedded raster, no fonts, no editor metadata, under
  4 KB each. Run them through SVGO with default settings.
- PNGs optimised (oxipng or pngquant). No transparency on the Apple touch icon
  or the Marketplace logo.
- Text in raster images uses a font with a free licence (for example Inter or
  IBM Plex Sans), and the source files (SVG or Figma export) go in
  `docs/assets/source/`.
- Nothing that implies endorsement by GitHub, GitLab, Microsoft, Cursor or any
  other company, and no third-party logos.
- Write the pull request description in plain Australian English: which
  concept was chosen and why, the hex values, contrast ratios, and a
  before/after screenshot of the docs header in light and dark mode
  (`uv run --group docs mkdocs serve`).
- Conventional commit messages, for example `docs: add feature-complete logo
  and brand assets`.
