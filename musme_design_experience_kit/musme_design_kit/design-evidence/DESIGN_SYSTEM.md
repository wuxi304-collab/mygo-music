# musme Design & Experience — Design System

- **Status:** Current branch `musme/design-experience`, HEAD `1c9f64e929eee91c03debe109283fd6f6f29dc5e`; remediation remains uncommitted and the verified build has `vcs.modified=true`. Current tests, new UI regressions `-count=5`, Windows/amd64 rebuild, screenshots and four-scenario performance passed. D0–D5 measurements remain historical. Release acceptance is **PARTIAL / BLOCKED** for untested native/hardware/listening gates
- **Branch:** `musme/design-experience`
- **UI runtime:** MyGo `v0.9.0`, native `ui` package, Windows/amd64, no cgo
- **Design reference:** `musme_design_experience_kit/musme_design_kit`

This document defines the visual and interaction contract for the native app. It does not claim that every capability is implemented; current capability and verification status belongs in `FEATURE_MATRIX.md` and `DESIGN_ACCEPTANCE.md`.

## 1. Direction

Music is the primary content. Chrome is quiet, compact and native. Copper is reserved for brand, focus, playback and selected states; the everyday surface is limestone white or graphite. The interface uses opaque surfaces, modest radii and no full-window gradient, glass stack, heavy shadow or decorative dashboard.

The candidate wordmark is drawn as the existing/native sans-serif text plus the original wave mark. The kit's SVG wordmark is not used because MyGo deliberately does not render SVG text. No font files are redistributed.

## 2. Color tokens

All colors are logical-pixel UI colors. Theme selection follows the app's light/dark/system setting and MyGo's desktop preferences.

| Token | Light | Dark | Use |
|---|---|---|---|
| canvas | `#F7F5F2` | `#171819` | window and page background |
| sidebar | `#F0EDE9` | `#1D1E20` | navigation and player rail |
| surface | `#FCFBF9` | `#232426` | cards, fields and controls |
| surfaceHover | `#EEEAE5` | `#2E3032` | pointer hover |
| text | `#242321` | `#F1EFEB` | primary text |
| secondary | `#635F59` | `#C1BDB6` | supporting text |
| muted | `#746F69` | `#A09D96` | metadata and disabled copy |
| border | `#DEDAD4` | `#3B3C3E` | separators and outlines |
| accent | `#A05C32` | `#D5A072` | brand, play, selection, focus |
| accentHover | `#864725` | `#E6B58B` | accent hover |
| onAccent | `#FFFFFF` | `#211A15` | text on accent |
| selection | `#EDE0D4` | `#393027` | selected row and item |
| focus | `#9A522D` | `#E2AD80` | keyboard focus ring |
| success | `#29735C` | `#70C6A3` | success status |
| warning | `#956012` | `#E8B56A` | warning status |
| danger | `#B63D3D` | `#F18D89` | destructive/error status |

The table is transcribed from the supplied `musme_design_kit/design/tokens.json`. Its byte identity is recorded in the repository kit's `design-evidence/README.md`; the kit does not establish an author, generator, prompt, date, license or upstream URL, so none is claimed here.

Rules:

- Copper is not a general-purpose fill. Large areas use canvas/surface/sidebar.
- Unknown, unavailable and not-scanned are text states, never zero-valued metrics.
- Disabled controls retain a readable label and, where the reason matters, expose the reason in tooltip/help text.
- High-contrast desktop preferences strengthen borders, muted text and focus. App tests must not depend on a particular desktop accent color.

## 3. Typography

Use the system UI font through MyGo. Do not bundle fonts.

| Role | Size | Weight | Line height | Use |
|---|---:|---:|---:|---|
| page title | 30 | 600 | 1.25 | top-level page heading |
| section | 20 | 600 | 1.35 | content section |
| body | 14 | 400 | 1.5 | controls and primary copy |
| caption | 12 | 400 | 1.5 | metadata and secondary copy |
| lyrics | 30 default (22–44) | 800 | 1.25 | timed lyric lines share the reading size; quiet lines fade |
| lyric translation | 17 | 600 | native | translation beneath the original |

Windows preference order: `Segoe UI Variable`, `Segoe UI`, `Microsoft YaHei UI`, then the platform sans-serif fallback. MyGo's text scale preference is applied on top of the base size. Text must truncate with an accessible full value rather than force the window wider.

## 4. Spacing, sizing and radii

Base spacing unit: 4 logical px.

| Token | Value |
|---|---:|
| space scale | 4, 8, 12, 16, 20, 24, 32, 40, 48 |
| control radius | 8 |
| cover radius | 10 |
| panel radius | 12 |
| hero radius | 16 |
| pill radius | 999 |
| sidebar wide | 224 |
| sidebar compact | 64 |
| player bar | 92 |
| main padding | 32 |
| content max width | 1600 |
| inspector | 320 |
| list row | 52 |
| icon | 20 |
| minimum hit target | 40 |

At 125/150/200% scaling, dimensions remain logical pixels and the native renderer scales them. Current 125%/150% PNGs use `ui.Tester.SetScale` headless raster coverage; they do not verify physical displays or Windows system scaling. Native 200% remains NOT_TESTED. Narrow layouts reduce padding and secondary actions before shrinking required playback controls below their hit targets.

## 5. Layout

- **1280 and wider:** 224 px navigation, adaptive content, optional 320 px inspector.
- **960–1279:** content takes priority; inspectors are overlays; secondary home entries wrap.
- **Below 960:** 64 px compact navigation with tooltips; no horizontal page overflow.
- **Settings:** category navigation, selected setting list and preview. The preview moves below the list when width is insufficient.
- **Player:** one full-width bar bound to the same player model as every other playback surface. Cover/title/favorite, transport, progress and independent lyric/queue/device/volume controls remain available.

Required controls never disappear merely because the window is narrow. Secondary labels may collapse to icons only when the icon remains accessible.

## 6. Native components

| Component | Contract |
|---|---|
| NavItem | icon plus label; selected and focus states; compact mode exposes tooltip |
| IconButton | 40 px minimum target, 20 px artwork, tooltip and accessibility label |
| CoverTile | square cover with 10 px radius; real artwork or original placeholder; open/play/queue actions |
| TrackRow | 52 px base row; title/artist/duration; current, selected, offline and focus states |
| ToggleRow | title, explanatory copy and real persisted value; disabled reason when applicable |
| StatusText | explicit known/unknown/unavailable/not-scanned/error wording |
| Inspector | 320 px panel or overlay at narrower widths; bound to real model data |
| EmptyState | one clear next action, no invented metrics |
| PlayerBar | shared transport state; seek preview is separate from committed seek |
| SignalInspector | source and measured signal fields only; unknown fields stay unknown |
| LyricsStage | current line follows the player clock; seek only on valid timestamps |
| VaultStrip | collapsible real audit summary; metric opens the Vault workspace |
| VaultWorkspace | read-only indexed evidence; measured zero differs from not scanned; unscanned metrics do not filter; incomplete duplicate identity and lyric read errors stay explicit; progress, cancel, retry and export are real |
| CommandPalette | local results, keyboard navigation, debounce and rejection of stale replies; Escape/backdrop cancel pending work; running source calls are not claimed cancellable |
| QueueDrawer | native modal over one shared queue; per-build snapshot and stable song focus; current row protected; clear preserves Previous history; edits preserve playback and use stable IDs |
| TrackContextMenu | capability-gated real play, queue and route actions; unavailable sources do not expose dead links |
| LabPreview | real persisted settings; synthetic visuals are visibly marked Demo |

Components reuse MyGo widgets and base widgets where possible so keyboard, focus, disabled and accessibility behavior remain native.

## 7. Focus and accessibility

- Every interactive control has a unique stable key and a meaningful accessibility label.
- Focus is visible with the theme focus token and survives route changes through a persistent `ui.Handle`.
- Pointer artwork is decorative; labels name actions rather than describing icons.
- Keyboard order follows visual order. Escape closes transient surfaces; Enter activates; arrows navigate lists and command results.
- Motion uses MyGo's `ReduceMotion` preference. App-specific animated values also honor reduced motion and economy mode.
- Color is never the only status signal: text/icon and control state accompany it.

## 8. Motion policy

| Interaction | Target | Reduced/economy fallback |
|---|---:|---|
| hover/focus | 120 ms | immediate |
| toggle/selection | 160 ms | immediate |
| drawer/inspector | 220 ms | direct display |
| cover-to-stage | 320 ms | no positional movement |
| audio-reactive visual | at most 60 fps active | 30 fps, static, or stopped |

Only active animations request frames. Hidden/minimized windows, paused audio-reactive visuals and reduced motion stop nonessential frame loops in the motion policy. Current automated tests passed; native hidden/minimized behavior remains NOT_TESTED. Existing upstream smoke settings remain compatible and default off.

## 9. Asset policy

- Original wave mark and functional icons may be embedded as SVG and parsed once with `ui.MustParseSVG`.
- MyGo supports SVG paths, basic shapes, groups, opacity and `currentColor`; it does not render SVG text. Native text is used for the wordmark.
- The app icon remains the existing product icon during this iteration. Candidate kit icons are not installed over the released application icon.
- Cover art comes from the track/album source. Missing art uses the original placeholder; concept-image covers are never production assets.
- Candidate kit assets and concept images are supplied references, not provenance evidence. Their exact file identities and unknown authorship/licensing limitations are recorded in the repository kit's `design-evidence/README.md`.
- No network asset, font download or third-party runtime is required.

## 10. Content truthfulness

The UI does not infer lossless quality from a file extension, bit-perfect output from an exclusive-mode label, lyrics availability from a filename, or playback state from a static image. Signal shows source, decoded PCM, DSP, resampling, output API, negotiated format and device only when the corresponding model fields are known. Everything else reads Unknown/未知 or Not scanned/未扫描.

## 11. Historical D0 evidence

The baseline binary is unavailable. The following size/hash are historical records and cannot be independently reverified.

- Baseline commit: `a2a3302` on `musme/release-1.0.3`; work branch cut before UI edits.
- Baseline tests: `go test ./internal/...` — all nine packages passed.
- Baseline static check: `go tool mygo vet .` — exit 0, no findings.
- Baseline build: `go tool mygo build -platform windows/amd64 -skip-installer` — success, 29,762,560 bytes.
- Baseline SHA-256: `496e1457175a5d11be8addcd2a7c43755779672e01a0b736e909acd9e85b9549`.
- Baseline screenshots: `design-evidence/baseline/home-empty.png` (isolated empty library) and the supplied before/concept references under `musme_design_experience_kit/musme_design_kit/references/`.
- Performance baseline: `PERFORMANCE_PROFILE.md`; GPU utilization remains **NOT_TESTED**.
