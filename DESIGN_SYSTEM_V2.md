# DESIGN_SYSTEM_V2 — musme 2.0

**Implementation:** `internal/app/tokens.go` (numbers), `internal/app/ui_kit.go` (palette, theme, motion), `internal/app/ui_main.go` (shell).
**Status:** tokens introduced; page headings and section titles consume them. Full component migration is PARTIAL and tracked in `COMPONENT_LIBRARY.md`.

## 1. Direction

Graphite neutrals, warm copper as the only brand accent, real music artwork as the only large colour field. Opaque surfaces, one hairline, modest radii. No full-window gradient, no glass stack, no card-on-card nesting, no decorative shadow.

The interface is a native desktop application, not a web page in a frame. Platform text scaling, high contrast, reduced motion and DPI scaling are inherited, never re-implemented.

## 2. Colour contract

The palette is defined once in `paletteFor`. A component takes colours from `a.pal`; the segmented track, capsule, divider and shadows use the same semantic token source.

| Token | Light | Dark | Use |
|---|---|---|---|
| canvas | `#F7F5F2` | `#171819` | page background |
| sidebar | `#F0EDE9` | `#1D1E20` | navigation rail |
| surface | `#FCFBF9` | `#232426` | raised content, panels |
| surfaceHover | `#EEEAE5` | `#2E3032` | pointer hover |
| text | `#242321` | `#F1EFEB` | primary text |
| muted | `#746F69` | `#A09D96` | secondary text |
| faint | `#8A857E` | `#7F7D78` | tertiary and disabled |
| border | `#DEDAD4` | `#3B3C3E` | hairline |
| accent | `#A05C32` | `#D5A072` | brand, play, selection |
| onAccent | `#FFFFFF` | `#211A15` | text on accent |
| onSelection | derived from accent, ≥ 4.5:1 | `#D5A072` | text on selection; keeps brand hue without failing contrast |
| selection | `#EDE0D4` | `#393027` | selected row |
| focus | `#9A522D` | `#E2AD80` | keyboard focus ring |
| success | `#29735C` | `#70C6A3` | measured success |
| warning | `#956012` | `#E8B56A` | measured warning |
| danger | `#B63D3D` | `#F18D89` | error and destructive |

Rules:

- Copper is an accent, never a large fill.
- Status is never colour alone: text or icon accompanies it.
- Unknown, not scanned and unavailable are text states, not zero values.
- High contrast strengthens border, muted text and focus; it never changes the accent hue.

## 3. Typography

The system UI font is used. Windows prefers Segoe UI Variable, then Segoe UI, then Microsoft YaHei UI. The desktop text scale multiplies the base, and the layout must survive 200%.

| Role | Token | Size | Weight | Line height |
|---|---|---:|---:|---:|
| page title | `typePageTitle` | 30 | 700 | 1.25 |
| section | `typeSection` | 19 | 700 | 1.3 |
| body | `typeBody` | 14 | 400 | 1.45 |
| caption | `typeCaption` | 12 | 400 | 1.4 |
| micro | `typeMicro` | 10.5 | 600 | 1.3 |
| lyrics | `settings.LyricsSize` | 22–44 | 800 | 1.25 |

No bundled font. No SVG text. A label truncates with an accessible full value rather than widening the window.

## 4. Spacing, sizing, radii

From `tokens.go`:

| Token | Value |
|---|---:|
| space1 … space12 | 4, 8, 12, 16, 20, 24, 32, 40, 48 |
| radiusControl | 8 |
| radiusCover | 10 |
| radiusPanel | 12 |
| radiusHero | 16 |
| radiusPill | 999 |
| sidebarWide / sidebarCompact | 224 / 64 |
| layoutNarrow | 960 |
| playerBarH | 92 |
| contentMaxWidth | 1400 |
| minHitTarget | 40 |
| readableMaxWidth | 720 |

`contentWidth`, `pagePadding` and `navWidthFor` are the helpers for capping and adapting a page.

## 5. Modes

| Mode | State | Implementation |
|---|---|---|
| Light | IMPLEMENTED | `Appearance: light`, MyGo theme |
| Dark | IMPLEMENTED | `Appearance: dark` |
| System | IMPLEMENTED | default; follows desktop appearance |
| Album Adaptive | IMPLEMENTED | `themePalette` derives restrained shell surfaces from the current cached cover, keeps the Copper action accent, and enforces measured text contrast |
| Reduced Motion | IMPLEMENTED | desktop preference and `motionSuspended`; cuts positional animation, keeps state changes |
| Performance Mode | PARTIAL | `LowPower` stops fog, smoke, sparks and morphs; deterministic idle tests pass, but native GPU frame cost is not measured |

Album Adaptive changes a small number of colour tokens, not introduce a second palette. It preserves contrast: text on an adapted surface is chosen by computed luminance, and the copper brand accent remains for actions.

## 6. Motion

| Interaction | Token | Duration | Reduced motion |
|---|---|---:|---|
| hover | `motionHoverDuration` | 120 ms | immediate |
| selection | `motionSelectDuration` | 160 ms | immediate |
| drawer / inspector | `motionDrawerDuration` | 220 ms | direct display |
| cover → stage | `motionStageDuration` | 320 ms | no positional movement |
| photo crossfade | `motionPhotoDuration` | 800 ms (within the 600–1000 ms band) | cut |

Only active animation requests frames. Hidden or minimised windows, paused playback and performance mode stop non-essential loops. UI animation never runs on the audio thread.

## 7. Component states

Every interactive component supports, where applicable: Normal, Hover, Pressed, Focused (keyboard), Selected, Disabled, and Loading. Disabled controls keep a readable label and expose the reason through tooltip or description. Focus is visible with the focus token and does not rely on hover.

## 8. Prohibitions

- No page-local colour, spacing or easing constants.
- No generic card grid used as page layout.
- No glass panel over artwork; no nested cards.
- No pill-shaped ordinary buttons (chips and segmented controls only).
- No invented metrics, quality badges or waveform.
- No decorative motion when the window is idle or audio is paused.

## 9. Adoption plan

1. DONE — `albumCard` and generic cover cards now share `coverCardShell`, while navigation, menu and metadata contracts remain component-specific.
2. Migrate `browseTitle`, `section` and page headers to one `SectionHeader`.
3. Replace the two Home audit cards with player/Now Playing routes.
4. DONE — Album Adaptive now derives contrast-safe shell tokens from the current cached cover while preserving the Copper action accent.
5. Capture the 2.0 evidence matrix at four window sizes and four DPI scales.
