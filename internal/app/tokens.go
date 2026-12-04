package app

import "time"

// Design tokens are the one place the app's spacing, radii, type and motion
// numbers live. They are untyped constants so existing layout code can keep
// using them in float32 arithmetic without conversions.
//
// The values are the contract in DESIGN_SYSTEM_V2.md. A component that needs a
// number should take it from here rather than repeat a literal, so a theme
// change stays a change of tokens and not a search for stray values.
const (
	// Spacing is a 4-point scale. Use the nearest step; do not invent 5, 7,
	// 9, 13 or 18 except where a platform hit target demands it.
	space1  = 4
	space2  = 8
	space3  = 12
	space4  = 16
	space5  = 20
	space6  = 24
	space8  = 32
	space10 = 40
	space12 = 48

	// Radii. Controls are not pills unless the control is a chip or a toggle.
	radiusControl = 8
	radiusCover   = 10
	radiusPanel   = 12
	radiusHero    = 16
	radiusPill    = 999

	// Layout. The content column stops growing at contentMaxWidth so a wide
	// monitor does not stretch a row of four albums across two metres.
	sidebarWide      = 224
	sidebarCompact   = 64
	layoutNarrow     = 960
	playerBarH       = 92
	trackRowH        = 52
	contentMaxWidth  = 1400
	pagePaddingWide  = 32
	pagePaddingTight = 20

	// Type roles, in logical pixels. These match the roles in the design
	// system document; the system text scale is applied on top by the theme.
	typePageTitle  = 30
	typeSection    = 19
	typeBody       = 14
	typeCaption    = 12
	typeMicro      = 10.5
	weightRegular  = 400
	weightMedium   = 500
	weightSemibold = 600
	weightBold     = 700

	// Hit targets. Pointer targets below this are a defect, not a style.
	minHitTarget = 40

	// Content widths.
	readableMaxWidth = 720
)

// Motion durations. Hover and selection stay short; a page or shared element
// transition may take longer; a photo crossfade is deliberately slow. Reduced
// motion and performance mode cut these to the direct state change.
const (
	motionHoverDuration  = 120 * time.Millisecond
	motionSelectDuration = 160 * time.Millisecond
	motionDrawerDuration = 220 * time.Millisecond
	motionStageDuration  = 320 * time.Millisecond
	motionPhotoDuration  = 800 * time.Millisecond
)

// contentWidth returns the width the page content may use, capped at
// contentMaxWidth and leaving the navigation and page padding out.
func contentWidth(c interface{ Size() (float32, float32) }) float32 {
	w, _ := c.Size()
	inner := w - navWidthFor(w) - 2*pagePaddingWide
	if inner > contentMaxWidth {
		return contentMaxWidth
	}
	if inner < 0 {
		return 0
	}
	return inner
}

// navWidthFor is navWidth without a context, for measurements made before the
// view builds. It follows the same breakpoint as navWidth.
func navWidthFor(w float32) float32 {
	if w < layoutNarrow {
		return sidebarCompact
	}
	return sidebarWide
}

// pagePadding returns the horizontal page padding for a window width: the
// wide padding when there is room, the tight one when there is not.
func pagePadding(w float32) float32 {
	if w-navWidthFor(w) < 720 {
		return pagePaddingTight
	}
	return pagePaddingWide
}
