# CINEMA_ARCHITECTURE — musme 2.0

**Code:** `internal/app/ui_nowplaying.go`, `ui_stage_styles.go`, `ui_cinema.go`, `backdrop.go`, `ui_gallery.go`, `internal/app/enrichment_media.go`.
**Status:** album, lyric, artist-photo and minimal playback stages are real. Artist + Lyrics remains unimplemented.

## 1. Current structure

```text
player bar cover
└─ nowPlayingLayer (morph, pull-down, Escape)
   ├─ backdrop      blurred cover + dominant colour + optional fog
   ├─ stage         lyrics / cover / retro styles
   ├─ panes         lyrics, queue, comments, episode
   └─ media         artist gallery images, cached from enrichment
```

The stage is one native layer over the shell, bound to the same `player.Player` clock as the bar and the queue. It never owns playback state.

## 2. Modes

| Mode | Status | What exists |
|---|---|---|
| Album | IMPLEMENTED | large cover, backdrop tint, transport, progress |
| Artist | IMPLEMENTED | `artistPortrait` rotates the artist's verified photos every 12 s, crossfading over 800 ms with a slow centre zoom; reduced motion cuts directly |
| Lyrics | IMPLEMENTED | timed and word-timed lyrics, offset, reading size, alignment, translation |
| Minimal | IMPLEMENTED | `minimalStage`: cover, title, artist and a 2 px progress line; no transport; fog and smoke off; Space and Escape kept |
| Artist + Lyrics | NOT_IMPLEMENTED | no combined composition |

## 3. Motion and imagery rules

- Crossfade between photos, never a hard cut. Target 600–1000 ms, reduced motion cuts directly.
- A slow pan/zoom must preserve the subject; if the image has no stored focal point, use a centre crop and do not exaggerate the movement.
- The dominant colour is extracted from the current artwork (`dominantColor`). Lyric contrast is computed against the actual backdrop, not against a fixed dark overlay.
- Missing or unverified artist imagery falls back to the album cover. The app never generates a synthetic portrait of a real person.

## 4. Cancellation and correctness

The dangerous failure is an old track's image arriving after a fast skip.

- Media requests carry a generation and a track key; replies for another generation are dropped (`enrichment_media.go`).
- A request that is no longer current is cancelled where its context allows.
- The gallery is keyed by source and artist ID, so two artists with the same name cannot share images.
- The rotation keeps its index under the same key; a different artist resets to their first photo, so a fast skip cannot leave the previous artist's picture up (`TestArtistPortraitRotatesVerifiedPhotos`).
- A photo that fails to decode is skipped, not shown as a broken frame.

This needs a dedicated regression test: skip three times quickly and assert that only the current track's media is applied. It is listed as a gap until that test exists.

## 5. Planned modes

### Minimal

Hide transport chrome except a quiet progress line, keep the cover small or absent, stop fog and smoke, keep Space and Escape. It must be a display mode, not a new player.

### Screensaver

A separate window that shows the stage when the app is idle and unlocked. It must not keep the app awake, must stop requesting frames when hidden, and must release the audio device on close. Not implemented.

### Album Adaptive shell

The same dominant-colour pipeline can tint the shell's surface. This is a palette adaptation, not a new page. Not implemented; see `DESIGN_SYSTEM_V2.md`.

## 6. Evidence

| Item | State |
|---|---|
| Stage screenshots | earlier D3/D5 captures exist |
| Stage frame timing | earlier p95 1.1 ms on a 125% display, from `design-evidence/d5/` |
| Word timing | parser tests pass |
| Artist rotation | `build/phase5-frames/p5-portrait-1.png`, `p5-portrait-2.png` (tester frames, not native) |
| Minimal mode | `build/phase5-frames/p5-minimal.png` (tester frame, not native) |
| Fast-skip cancellation | `TestArtistPortraitRotatesVerifiedPhotos` |
| Audible listening | not performed |

No performance claim in this document is new; the older measurement is cited, not repeated.

## 7. Build order

1. **Done:** one ordered `cinemaModes` registry (Flow, Steps, Tilt, Cover Focus, Artist Portrait, Album Archive, Queue Wall, Minimal) drives selection, persistence and rendering.
2. **Done:** Artist Portrait rotates verified photos on the existing media cache, with the artist as the key.
3. **Done:** the fast-change regression test asserts a different artist never keeps the previous photo or credit.
4. **Done:** Minimal is a display mode, not a new player.
5. Still open: Artist + Lyrics in one composition, and focal-point pan (the zoom is a centre crop).
