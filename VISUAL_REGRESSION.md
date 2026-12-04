# VISUAL_REGRESSION — musme 2.0

**Rule for this document:** a design is reviewed from a real running build, not from a mockup. This pass did not run the app's window on this machine, so it does not claim a visual review of 2.0.

## 1. Evidence that exists

| Set | Location | What it shows |
|---|---|---|
| Baseline | `design-evidence/baseline/` | pre-redesign empty Home, Lab, accessibility tree |
| D2 | `design-evidence/d2/` | Listening Home, Signal popover, 1440×900 and 900×700 |
| D3 | `design-evidence/d3/` | lyrics pane, stage, Lab, narrow Lab, draft dialog |
| D4 | `design-evidence/d4/` | Vault, Lens, queue drawer, light/dark/narrow |
| D5 | `design-evidence/d5/` | Home, song list, Stage, Signal, Vault, Lens, Lab at 1280×800, 1440×900, 1920×1080; empty Home; performance and library manifests |
| Kit references | `musme_design_experience_kit/` | supplied references, not runtime evidence |

These are earlier-iteration captures. They do not include the cover-provenance inspector or the new tokenised headings added in this pass.

## 2. What 2.0 needs, and its state

| Surface | Required sizes | State |
|---|---|---|
| Home | 1280×800, 1440×900, 1920×1080 | NOT_CAPTURED for 2.0 |
| Song rows | same | NOT_CAPTURED |
| Album / artist | same | NOT_CAPTURED |
| Now Playing / stage | same | NOT_CAPTURED |
| Lyrics | same | NOT_CAPTURED |
| Queue | same | NOT_CAPTURED |
| Signal | same | NOT_CAPTURED |
| Vault + cover reasons | same | NOT_CAPTURED (new inspector text) |
| Enrichment / review | same | NOT_CAPTURED |
| Settings + Lab + security status | same | NOT_CAPTURED (new read-only rows) |
| Mini player / notch | platform-dependent | NOT_CAPTURED |

Theme matrix: light, dark, system. Album Adaptive is not implemented, so there is nothing to capture.

DPI matrix: 100%, 125%, 150%, 200%. Earlier D5 evidence covers a 125% Stage timing run; no 2.0 DPI capture exists.

## 3. How to capture it

The existing harness already saves deterministic frames:

```bash
MM_FRAMES=design-evidence/2.0 go test ./internal/app -run TestDesignD5
```

The D5 test builds each required surface in `ui.NewTester` at the logical sizes and writes PNGs. For 2.0, extend it to include:

- the Vault song inspector with each `CoverSource` value;
- the Lab security status rows;
- Home after the P2 restructure;
- the stage at 100/150/200% scaling.

Native DPI acceptance still requires running the real window and inspecting it; a headless tester frame is not a substitute.

## 4. Checklist for a human review

1. Type scale: page title, section, body and caption are distinguishable without relying on colour.
2. Information hierarchy: music first; technical metrics are reachable, not dominant.
3. Spacing: 4-point rhythm; no stray 5/7/9/13/18 except hit targets.
4. Radii: control 8, cover 10, panel 12, hero 16.
5. Focus: every keyboard focus ring is visible on both themes and against artwork.
6. Contrast: lyric text over a backdrop passes computed contrast; disabled text remains readable.
7. Alignment: shelf titles, card baselines and row columns line up across widths.
8. Density: no extreme empty bands at 1920 px; no crushed controls at 960 px.
9. Language: no English string inside the Chinese UI.
10. Truthfulness: no quality claim, waveform or count without its data.

## 5. Defects found by source inspection (not by screenshot)

- The Home hero was 248 px tall even with nothing playing; phase 2 cuts it to 208 px with a 140 px cover, but no new screenshot exists yet.
- Two 292 px audit cards sat beside it; phase 2 cuts them to 100 px but keeps the right rail, and they are not visually re-reviewed.
- The page column had no maximum width; phase 2 caps Home at 1400 px, measured only by code and frame tests.
- The Vault inspector previously could not explain a missing cover; this pass adds the reason.
- The disclosure panel animates from zero height, so a single-frame test could not see it; the test helper now settles it.

These are recorded as findings, not as visual approvals.

## 6. Phase 2 status

Home was rendered through `ui.NewTester` with `MM_FRAMES` and inspected at 1440×900 and 900×700:

- `build/phase2-frames/d2-home-light.png`
- `build/phase2-frames/d2-home-narrow.png`
- `build/phase2-frames/d2-home-dark.png`
- `build/phase2-frames/d2-signal-*.png`

The inspection found one real narrow-window defect: the four Library Insights metrics crushed the title to an ellipsis. The metrics now hide below 900 px of content width, and the re-rendered 900×700 frame shows the title and detail entry again.

These are tester-rendered frames, not screenshots of a native window. **No DPI matrix, no full surface matrix, no lossless-library Home, and no human listening session was performed.** The new shelves are structurally tested but only the populated Recent/Playlist Home was visually reviewed.

## 7. Phase 3 status

The player bar was rendered through `ui.NewTester` with `MM_FRAMES` at 880, 1000 and 1180 logical px:

- `build/phase3-frames/bar-widths.png`

It shows the cover, title, like, transport, progress, Signal entry, lyrics, queue and volume at every width, with the unmeasured quality reduced to one icon. The bar crop in the frame test used the wide sidebar width even when the window takes the compact navigation, so the 880 px row lost its cover; it now crops from the actual navigation width. These are tester-rendered frames, not native-window screenshots, and the light theme only was reviewed.

## 8. Phase 5 status

Cinema and the artist page were rendered through `ui.NewTester` with `MM_FRAMES`:

- `build/phase5-frames/p5-portrait-1.png`, `p5-portrait-2.png`: Artist Portrait before and after a 12 s rotation, the photo crossfaded with its credit.
- `build/phase5-frames/p5-minimal.png`: Minimal mode at 1200×800, cover, title, artist and the quiet progress line, no transport.
- `build/phase5-frames/p5-artist-1200.png`, `p5-artist-760.png`: the artist page header and tab row at both widths, the photo at 140 px in the narrow one.

The artist frames also show the Collaborations line derived from the fixture's real credits. The frames use fixture artists and photos, not a real library. The rotation was reviewed at two moments only, and the crossfade itself was not seen frame by frame. These are tester-rendered frames, not native-window screenshots; only the light theme of the artist page and the dark Cinema surface were reviewed.
