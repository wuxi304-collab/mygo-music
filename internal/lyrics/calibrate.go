package lyrics

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Shift moves every line and word without changing their relative timing.
func Shift(lines []Line, offset time.Duration) []Line {
	out := cloneLines(lines)
	for i := range out {
		out[i].At += offset
		out[i].End += offset
		for j := range out[i].Words {
			out[i].Words[j].Start += offset
			out[i].Words[j].End += offset
		}
	}
	return out
}

// ShiftFrom anchors one line and moves it and the later lines by the same amount.
func ShiftFrom(lines []Line, index int, at time.Duration) ([]Line, bool) {
	if index < 0 || index >= len(lines) {
		return cloneLines(lines), false
	}
	return Shift(lines, at-lines[index].At), true
}

// SetWordTiming changes one sourced word timing without inventing the others.
func SetWordTiming(lines []Line, lineIndex, wordIndex int, start, end time.Duration) ([]Line, bool) {
	if lineIndex < 0 || lineIndex >= len(lines) || wordIndex < 0 || wordIndex >= len(lines[lineIndex].Words) {
		return cloneLines(lines), false
	}
	line := lines[lineIndex]
	if start < line.At || end <= start || line.End > line.At && end > line.End {
		return cloneLines(lines), false
	}
	out := cloneLines(lines)
	out[lineIndex].Words[wordIndex].Start = start
	out[lineIndex].Words[wordIndex].End = end
	return out, true
}

// EncodeLRC exports timed original and translation lines, refusing fields LRC cannot preserve.
func EncodeLRC(lines []Line) (string, error) {
	if len(lines) == 0 {
		return "", errors.New("lyrics: no timed lines to export")
	}
	var out strings.Builder
	for i, line := range lines {
		if line.At < 0 || line.End < 0 || line.Transliteration != "" || line.Singer != "" || line.Harmony != "" {
			return "", fmt.Errorf("lyrics: line %d has timing or metadata LRC cannot preserve", i+1)
		}
		for _, word := range line.Words {
			if word.Start < 0 || word.End < 0 {
				return "", fmt.Errorf("lyrics: line %d has negative word timing", i+1)
			}
		}
		fmt.Fprintf(&out, "[%s]", clock(line.At))
		if len(line.Words) == 0 {
			fmt.Fprintf(&out, "%s[%s]\n", line.Text, clock(line.End))
			if line.Translation != "" {
				fmt.Fprintf(&out, "[%s]%s\n", clock(line.At), line.Translation)
			}
			continue
		}
		for _, word := range line.Words {
			fmt.Fprintf(&out, "[%s]%s", clock(word.Start), word.Text)
		}
		fmt.Fprintf(&out, "[%s]\n", clock(line.End))
		if line.Translation != "" {
			fmt.Fprintf(&out, "[%s]%s\n", clock(line.At), line.Translation)
		}
	}
	return out.String(), nil
}

func cloneLines(lines []Line) []Line {
	out := slices.Clone(lines)
	for i := range out {
		out[i].Words = slices.Clone(out[i].Words)
	}
	return out
}

func clock(at time.Duration) string {
	if at < 0 {
		at = 0
	}
	minutes := int64(at / time.Minute)
	seconds := int64(at / time.Second % 60)
	milliseconds := int64(at / time.Millisecond % 1000)
	return fmt.Sprintf("%02d:%02d.%03d", minutes, seconds, milliseconds)
}
