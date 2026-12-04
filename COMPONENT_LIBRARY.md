# COMPONENT_LIBRARY — musme 2.0

**Scope:** the 20 components named by the 2.0 brief. Each row names real code. A component is not called implemented because a picture of it exists.

**State support:** MyGo's `ButtonBase`, `SliderBase`, `TextInputBase`, `List` and menu primitives supply hover, pressed, focus, disabled and keyboard behaviour. `Selected` and `Loading` are implemented per component where the row says so.

## Inventory

| # | Component | Code | Status | States / notes |
|---:|---|---|---|---|
| 1 | Sidebar | `ui_main.go` `sidebar`, `compactSidebar` | IMPLEMENTED | selected, hover, focus, compact-with-tooltip; width from tokens (alias pending) |
| 2 | NavItem | `ui_main.go` `navItem` | IMPLEMENTED | selected, hover, focus, disabled by source capability; 40 px target |
| 3 | Breadcrumb | `ui_main.go` `breadcrumbItems`, `breadcrumb` | VERIFIED | album, artist and playlist trails from loaded metadata; parent link returns Home; `TestAlbumBreadcrumbReturnsToLibrary` |
| 4 | AlbumCard | `ui_album.go` `albumCard`; shared `ui_pages.go` `coverCardShell` | IMPLEMENTED | hover lift, play affordance, context menu, open page; shared artwork shell keeps album-specific navigation and actions |
| 5 | ArtistCard | `ui_search.go` `artistCard` | IMPLEMENTED | cover, name, open page; hover and focus native |
| 6 | TrackRow | `ui_pages.go` `trackRow` | IMPLEMENTED | current, hover, selected (accent tint), unavailable, like, context menu, album link |
| 7 | PlaylistTile | `ui_pages.go` `playlistCard` | IMPLEMENTED | uses shared cover card; play affordance; owner and count |
| 8 | PlayerDock | `ui_player.go` `playerBar` | IMPLEMENTED | cover, title, artist, like, transport, seek, Playback Details, lyrics, queue, volume; every control keeps its 40 DIP target at 880 px, the details entry is icon-only until a quality is measured, and an empty queue disables previous/play/next |
| 9 | WaveSeekBar | `ui_player.go` `scrubber` | PARTIAL | real drag preview/commit, keyboard, live FFT smoke; **no stored waveform**, so the plain bar is the honest fallback |
| 10 | TransportButton | `ui_player.go` `transport` | IMPLEMENTED | shuffle/prev/play/next/repeat; play icon crossfade; 40 px targets |
| 11 | QueueDrawer | `ui_queue.go` `queueDrawerView` | IMPLEMENTED | modal, per-build keys, stable focus, real jump/next/remove/move/clear, current-row protection |
| 12 | SignalInspector | `ui_signal.go` `signalPopover`, `signalFields` | IMPLEMENTED | known/unknown fields, source vs decoded vs device, real Settings route |
| 13 | CommandPalette | `ui_lens.go` `lensView` | IMPLEMENTED | Ctrl/Cmd+K, debounce, stale-reply guards, keyboard navigation, real commands |
| 14 | ArtworkPicker | `ui_gallery.go`, enrichment gallery | PARTIAL | real gallery images, favorites and import; no per-track artwork candidate picker |
| 15 | LyricsPicker | `ui_lyrics_workbench.go`, review queue | PARTIAL | import, preview, apply/discard, session draft; no multi-candidate lyric browser |
| 16 | GalleryViewer | `ui_gallery.go` | IMPLEMENTED | full-bleed image view, credit, favorite/exclude, keyboard close |
| 17 | SegmentedControl | `ui_kit.go` `segmented` | IMPLEMENTED | sliding capsule, keyboard, focus, disabled where used; track/capsule/divider/shadow colours come from `paletteFor` |
| 18 | ContextMenu | native `ui.Menu`, `ui_songmenu.go` | IMPLEMENTED | capability-gated actions, no dead entries |
| 19 | Skeleton | `ui_skeleton.go` | IMPLEMENTED | page, track and playlist skeletons; shimmer respects reduced motion where wired |
| 20 | Toast | `ui.Context.Toast`, `a.toast` | IMPLEMENTED | single line, cleared after paint; no stacked history |

## Support primitives (not in the 20, but shared)

| Primitive | Code | Notes |
|---|---|---|
| Cover / cover fill | `ui_kit.go` `cover`, `coverFill` | real bitmap, fade-in, placeholder, clipped by radius |
| IconButton | `ui_kit.go` `iconButton`, `roundButton` | 40 px target, tooltip, label |
| PillButton | `ui_kit.go` `pillButton` | primary action only |
| Empty state | `ui_pages.go` `empty`, `emptyHome` | one next action; no invented metrics |
| Paged list footer | `ui_kit.go` `pageFoot` | loading/error/retry |
| Artwork cache | `artwork.go` | LRU by bytes, pixel budget, backdrop, tint |
| Theme | `ui_kit.go` `paletteFor`, `applyDesignTheme` | light/dark/system, high contrast, text scale |

## Known debt

1. WaveSeekBar cannot become a waveform until the player stores or precomputes real peaks; drawing random bars is forbidden.
2. ArtworkPicker and LyricsPicker need a candidate model before they can move from PARTIAL.
3. Not every list uses a skeleton; some error paths show an empty state immediately.

## Verification approach

- Existing UI tests find components by accessibility label and exercise clicks/keys, not pixels.
- Geometry tests cover the Signal and Lyrics Home cards and the 52 px track row.
- New 2.0 work must add a one-sentence behaviour test when input changes state, and must not test labels or default ordering.
