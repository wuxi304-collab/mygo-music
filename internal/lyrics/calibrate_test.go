package lyrics

import (
	"strings"
	"testing"
	"time"
)

// A global offset moves line and word clocks together without mutating the source.
func TestShiftMovesAllTiming(t *testing.T) {
	lines := []Line{{At: time.Second, End: 3 * time.Second, Words: []Word{{Text: "word", Start: time.Second, End: 2 * time.Second}}}}
	shifted := Shift(lines, 500*time.Millisecond)
	if shifted[0].At != 1500*time.Millisecond || shifted[0].Words[0].End != 2500*time.Millisecond {
		t.Fatalf("shifted=%+v", shifted[0])
	}
	if lines[0].At != time.Second {
		t.Fatal("source lines were changed")
	}
}

// Line calibration preserves the gaps after the selected anchor.
func TestShiftFromPreservesLaterGaps(t *testing.T) {
	lines := []Line{{At: time.Second, End: 2 * time.Second}, {At: 4 * time.Second, End: 5 * time.Second}}
	shifted, ok := ShiftFrom(lines, 0, 2*time.Second)
	if !ok || shifted[0].At != 2*time.Second || shifted[1].At != 5*time.Second {
		t.Fatalf("shifted=%+v ok=%v", shifted, ok)
	}
}

// Word edits must stay inside their line and reject an empty or reversed range.
func TestSetWordTimingRejectsInvalidRange(t *testing.T) {
	lines := []Line{{At: time.Second, End: 3 * time.Second, Words: []Word{{Text: "word", Start: time.Second, End: 2 * time.Second}}}}
	if got, ok := SetWordTiming(lines, 0, 0, 1500*time.Millisecond, 2500*time.Millisecond); !ok || got[0].Words[0].Start != 1500*time.Millisecond {
		t.Fatalf("valid edit=%+v ok=%v", got, ok)
	}
	for _, span := range [][2]time.Duration{{2 * time.Second, 2 * time.Second}, {2500 * time.Millisecond, 2 * time.Second}, {0, time.Second}, {time.Second, 4 * time.Second}} {
		if _, ok := SetWordTiming(lines, 0, 0, span[0], span[1]); ok {
			t.Fatalf("accepted invalid span %v", span)
		}
	}
}

// Timed export round-trips line ends and enhanced word timings through the existing parser.
func TestEncodeLRCRoundTrip(t *testing.T) {
	lines := []Line{
		{At: time.Second, End: 3 * time.Second, Text: "line", Translation: "translation"},
		{At: 4 * time.Second, End: 6 * time.Second, Words: []Word{{Text: "one", Start: 4 * time.Second, End: 5 * time.Second}, {Text: "two", Start: 5 * time.Second, End: 6 * time.Second}}},
	}
	text, err := EncodeLRC(lines)
	if err != nil {
		t.Fatal(err)
	}
	document, ok := ParseTimed(text)
	if !ok {
		t.Fatalf("exported text did not parse: %q", text)
	}
	parsed := FromSource(document)
	if len(parsed) != 2 || parsed[0].End != 3*time.Second || parsed[0].Translation != "translation" || len(parsed[1].Words) != 2 {
		t.Fatalf("text=%q parsed=%+v", text, parsed)
	}
	if !strings.Contains(text, "[00:04.000]") {
		t.Fatalf("missing explicit line clock: %q", text)
	}
}
