# RELEASE_ACCEPTANCE — musme 2.0, phase 2

**Date:** 2026-11-29
**Branch:** `musme/2.0` (cut from `musme/fidelity-audio-r0-r1-r3`, HEAD `b295dba`)
**Build:** `build/musme-2.0-dev/windows-amd64/musme.exe`
**Version string:** `1.0.3-dev` — deliberately a development build, not a stable release.

## 1. Gates

| Gate | Result | Evidence |
|---|---|---|
| Source audit exists | PASS | `PRODUCT_AUDIT.md` |
| Feature status uses the required vocabulary | PASS | `FEATURE_MATRIX.md` |
| Design system documented with implemented tokens | PASS | `DESIGN_SYSTEM_V2.md`, `internal/app/tokens.go` |
| Component inventory names real code | PASS | `COMPONENT_LIBRARY.md` |
| Enrichment engine documented and licence-checked | PASS | `ENRICHMENT_ENGINE.md` |
| Cinema architecture documented | PASS | `CINEMA_ARCHITECTURE.md` |
| Audio status documented without false claims | PASS | `AUDIO_ENGINE_STATUS.md` |
| Visual evidence recorded, including gaps | PASS | `VISUAL_REGRESSION.md` |
| Performance claims backed by measurement or absent | PASS | `PERFORMANCE_COMPARISON.md` |
| `go test ./internal/...` | **PASS** | all 11 packages, exit 0, 2026-11-29 |
| Windows build | **PASS** | MyGo v0.9.0, windows/amd64, 29.7 MB |
| SHA-256 manifest | PASS | `build/musme-2.0-dev/SHA256SUMS` |
| Music files untouched | PASS by design | no writer path; tests use temp directories |
| Chinese catalog complete | PASS | `internal/i18n` test |
| New behaviour tested | PASS | `TestCoverProvenance`, `TestHome`, `TestHomeLosslessAndRediscoverUseFacts` |
| Home renders music, not an audit hero | PASS | generic shelves; one greeting; 208 px Continue Listening; content width cap |
| Home mix rules are explainable | PASS | built only from `Recent` artists, scanned `Format`, and absent-from-`Recent`; no taste model |
| No Electron/WebView/cgo introduced | PASS | Go + MyGo only |
| No stable release published | PASS | no installer, no upload, no version bump |
| Audible playback | NOT PERFORMED | no listening session in this environment |
| 2.0 screenshot matrix | PARTIAL | Home light + narrow rendered and inspected; dark and other surfaces still open |
| DPI 100/125/150/200% for 2.0 | NOT PERFORMED | earlier 125% stage evidence only |
| Performance comparison for 2.0 | NOT PERFORMED | see `PERFORMANCE_COMPARISON.md` |

## 2. Build receipt

```text
MyGo!!!!! v0.9.0  build
○ Compiling windows/amd64
✓ Compiled windows/amd64  3.1s
• Copied 1 resources next to the executable
✓ Built musme 1.0.3-dev in 3.5s
  build/musme-2.0-dev/windows-amd64/
    musme.exe    29.7 MB
```

SHA-256 of `musme.exe` (phase 2 build):

```text
d61b443be1020fd914c8dc133a4692b960d7833c9572c782a7dec545abc6e8fb
```

The other files and hashes are in `build/musme-2.0-dev/SHA256SUMS`.

## 3. What changed in this phase

**Fixed baseline defects**

- 115 missing Simplified Chinese strings; catalog gate now passes.
- App package did not compile: Collapsible callback, two unused imports, stale `Rect.Bounds` test.
- Enrichment was enabled by default despite the requirement for explicit authorization; now off by default.
- Lab no longer exposed read-only security status; restored three status rows.
- Stale test labels for archive loading and Vault tasks corrected.

**New capability**

- Cover provenance recorded at scan time (`embedded`, `sidecar`, `none`, `unreadable`).
- Vault Covers metric reports the breakdown; the song inspector explains a missing cover.
- **Find Missing Covers** runs the existing artwork provider only for coverless tracks.
- One-time re-read of old index entries to backfill provenance without losing stable IDs.

**Design system foundation**

- `internal/app/tokens.go` with spacing, radii, type, motion, layout and content-width tokens.
- Page headings and section titles consume the tokens.

**Home restructure (P2)**

- One time-of-day greeting and the real library line replace three stacked welcomes.
- Continue Listening is 208 px with a 140 px cover, still driven by the shared player.
- All source sections render: track, album and playlist shelves, sideways for long libraries.
- Daily Mix uses up to three artists from `Recent`; Artist Spotlight uses the latest play.
- Hi-Fi reads the container format recorded at scan time (FLAC/WAV only); old index entries are re-read once.
- Rediscover lists library tracks absent from `Recent`, oldest first, and appears only after a real play.
- Home content is capped at 1400 px and centred; Signal/Lyrics cards are cut to 100 px but remain a right rail.

**PlayerDock cleanup (P3)**

- Every required bar control keeps a 40 DIP hit target at 880 px logical width; a regression test measures it.
- The quality badge is one quiet Signal icon until a stream reports a real quality, instead of an outlined "Unknown" chip.
- An empty queue disables previous, play and next rather than leaving controls that ignore a click.
- The bar height reads the layout token; the title keeps more room at narrow widths.
- Frame test cropped the bar from the fixed wide sidebar, hiding the cover at 880 px; it now uses the actual navigation width.

**Cinema and artist pages (P5)**

- Artist Portrait rotates every verified photo of the artist: 12 s each, an 800 ms crossfade and a slow centre zoom; reduced motion cuts directly.
- Rotation state is keyed by source and artist, so a fast change to another artist starts at their first photo; a test covers the change.
- Minimal is now a named display mode: cover, title, artist and a quiet progress line, no transport, with Space and Escape still working and fog and smoke off.
- The artist page shrinks its photo to 140 px below 900 px and drops the section title that repeated the chosen tab's word.
- The tabs row is now the first thing above the list; the loading skeleton matches it.

**Artist pages (P6 start)**

- The artist page lists their collaborators from the real credits on their songs, once each; an entry links to the artist page when the source provides one.
- Recording versions and album version comparison are still open.

## 4. Not accepted

This build does **not** satisfy the full 2.0 release gate. Not implemented or not verified:

- the Listening Journal, which needs play timestamps rather than an invented history;
- moving the Signal/Lyrics cards fully out of the top rail;
- Artist + Lyrics in one Cinema composition;
- recording version comparison on artist and album pages;
- Album Adaptive theme;
- professional audio (exclusive mode, gapless, PEQ, CUE);
- discovery rules and the listening journal;
- the 2.0 visual matrix and performance comparison.

It is a phase-1 development build for review, not a stable release.

## 5. Rollback

`git checkout b295dba` returns to the audited starting tree (with the pre-existing uncommitted changes preserved separately). Each phase commit can be reverted independently. No release artifact was installed over an existing version.
