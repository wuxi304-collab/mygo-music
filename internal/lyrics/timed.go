package lyrics

import (
	"regexp"
	"strconv"
	"strings"

	"musme/internal/music"
)

var (
	qrcLine          = regexp.MustCompile(`^\[(\d+),(\d+)\]`)
	qrcWord          = regexp.MustCompile(`\((\d+),(\d+),\d+\)`)
	wordTime         = regexp.MustCompile(`[<\[]((?:\d+:\d{2}(?:[.:]\d+)?))[>\]]`)
	bracketWordTimes = regexp.MustCompile(`\[\d+:\d{2}(?:[.:]\d+)?\]`)
	lineTime         = regexp.MustCompile(`^\[(\d+):(\d{2})(?:[.:](\d+))?\]`)
	endTime          = regexp.MustCompile(`\[(\d+):(\d{2})(?:[.:](\d+))?\]\s*$`)
)

// ParseTimed reads local lyrics with line or word timings. It accepts QRC,
// enhanced LRC/Folia, and LRC lines with an explicit ending timestamp.
// Ordinary start-only LRC is left to the app's existing LRC parser.
//
// This parser was adapted from JourunJ/mygo-music after reproducing issue #181.
// The fork's fallback order and type compatibility were verified locally; the
// import path and edge-case tests were adapted for musme.
func ParseTimed(text string) (*music.Lyrics, bool) {
	l, _, ok := ParseTimedInfo(text)
	return l, ok
}

// ParseTimedInfo is ParseTimed with what the text turned out to be: its
// format, or why nothing could be read from it.
func ParseTimedInfo(text string) (*music.Lyrics, Meta, bool) {
	var lines []music.LyricLine
	var translations []music.LyricLine
	sawQRC, sawWords, sawLineEnd := false, false, false
	byStart := make(map[int64]int)

	appendLine := func(line music.LyricLine) {
		if line.Text == "" && len(line.Words) == 0 {
			return
		}
		// Bilingual local lyrics often put the translation on a second line
		// with the same timestamp. Keep it instead of showing a duplicate row.
		if i, ok := byStart[line.Start]; ok && line.Translation == "" {
			if lines[i].Translation == "" && line.Text != "" {
				lines[i].Translation = line.Text
			}
			return
		}
		byStart[line.Start] = len(lines)
		lines = append(lines, line)
	}

	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if m := qrcLine.FindStringSubmatchIndex(raw); len(m) > 0 {
			sawQRC = true
			start, _ := strconv.ParseInt(raw[m[2]:m[3]], 10, 64)
			duration, _ := strconv.ParseInt(raw[m[4]:m[5]], 10, 64)
			body := raw[m[1]:]
			matches := qrcWord.FindAllStringSubmatchIndex(body, -1)
			if len(matches) == 0 {
				continue
			}
			line := music.LyricLine{Start: start, End: start + duration}
			for i, w := range matches {
				wordStart, _ := strconv.ParseInt(body[w[2]:w[3]], 10, 64)
				wordDuration, _ := strconv.ParseInt(body[w[4]:w[5]], 10, 64)
				from, to := w[1], len(body)
				if i+1 < len(matches) {
					to = matches[i+1][0]
				}
				wordText := body[from:to]
				if wordText != "" {
					line.Words = append(line.Words, music.LyricWord{
						Start: wordStart, End: wordStart + wordDuration, Text: wordText,
					})
					line.Text += wordText
				}
			}
			appendLine(line)
			continue
		}

		startMatch := lineTime.FindStringSubmatchIndex(raw)
		// In bracketed enhanced LRC, word timestamps may begin the line. Keep
		// the first one as a word when there are at least three, so the line's
		// leading word is not lost. Two timestamps stay line-timed because that
		// is the common shape of a same-time translation row.
		if len(bracketWordTimes.FindAllStringIndex(raw, -1)) >= 3 {
			startMatch = nil
		}
		if startMatch == nil && !wordTime.MatchString(raw) {
			continue
		}

		line := music.LyricLine{}
		body := raw
		if startMatch != nil {
			line.Start = parseClock(
				raw[startMatch[2]:startMatch[3]],
				raw[startMatch[4]:startMatch[5]],
				submatch(raw, startMatch, 3),
			)
			body = raw[startMatch[1]:]
		}

		// A timestamp at the very end is the line's explicit end, not lyric text.
		endMatch := endTime.FindStringSubmatchIndex(body)
		hasLineEnd := endMatch != nil
		if hasLineEnd {
			sawLineEnd = true
			line.End = parseClock(
				body[endMatch[2]:endMatch[3]],
				body[endMatch[4]:endMatch[5]],
				submatch(body, endMatch, 3),
			)
			body = strings.TrimSpace(body[:endMatch[0]])
		}

		matches := wordTime.FindAllStringSubmatchIndex(body, -1)
		if len(matches) > 0 {
			sawWords = true
		}
		if len(matches) == 0 {
			// Do not intercept ordinary [start] LRC lines: the legacy parser
			// handles those, including its established metadata path. Keep a
			// start-only row as a possible translation for timed lines beside it.
			if hasLineEnd && startMatch != nil {
				line.Text = strings.TrimSpace(body)
				appendLine(line)
			} else if startMatch != nil {
				line.Text = strings.TrimSpace(body)
				translations = append(translations, line)
			}
			continue
		}

		for i, w := range matches {
			wordStart := parseWordClock(body[w[2]:w[3]])
			from, to := w[1], len(body)
			if i+1 < len(matches) {
				to = matches[i+1][0]
			}
			wordText := body[from:to]
			if wordText == "" {
				continue
			}
			wordEnd := wordStart + 350
			if i+1 < len(matches) {
				wordEnd = parseWordClock(body[matches[i+1][2]:matches[i+1][3]])
			} else if line.End > wordStart {
				wordEnd = line.End
			}
			line.Words = append(line.Words, music.LyricWord{
				Start: wordStart, End: wordEnd, Text: wordText,
			})
			line.Text += wordText
		}
		if len(line.Words) > 0 {
			if line.Start == 0 {
				line.Start = line.Words[0].Start
			}
			if line.End == 0 {
				line.End = line.Words[len(line.Words)-1].End
			}
			appendLine(line)
		}
	}

	for _, translation := range translations {
		best, bestGap := -1, int64(1500)
		for i := range lines {
			gap := lines[i].Start - translation.Start
			if gap < 0 {
				gap = -gap
			}
			if lines[i].Translation == "" && gap <= bestGap {
				best, bestGap = i, gap
			}
		}
		if best >= 0 {
			lines[best].Translation = translation.Text
		}
	}

	if len(lines) == 0 {
		return nil, Meta{Reason: "no timed lines"}, false
	}
	format := "Enhanced LRC"
	switch {
	case sawQRC:
		format = "QRC"
	case !sawWords && sawLineEnd:
		format = "LRC with line ends"
	case !sawWords:
		format = "Timed LRC"
	}
	return &music.Lyrics{Lines: lines, Format: format}, Meta{Format: format}, true
}

// submatch returns an optional capture group without losing fractional digits.
func submatch(s string, indexes []int, group int) string {
	i := group * 2
	if len(indexes) <= i+1 || indexes[i] < 0 || indexes[i+1] < 0 {
		return ""
	}
	return s[indexes[i]:indexes[i+1]]
}

func parseWordClock(s string) int64 {
	parts := strings.SplitN(s, ":", 2)
	if len(parts) != 2 {
		return 0
	}
	second := parts[1]
	if i := strings.IndexAny(second, ".:"); i >= 0 {
		second = second[:i]
	}
	return parseClock(parts[0], second, fractionPart(parts[1]))
}

func fractionPart(s string) string {
	if i := strings.IndexAny(s, ".:"); i >= 0 {
		return s[i+1:]
	}
	return ""
}

func parseClock(minute, second, fraction string) int64 {
	m, _ := strconv.ParseInt(minute, 10, 64)
	s, _ := strconv.ParseInt(second, 10, 64)
	var ms int64
	if fraction != "" {
		n, _ := strconv.ParseInt(fraction, 10, 64)
		switch len(fraction) {
		case 1:
			ms = n * 100
		case 2:
			ms = n * 10
		case 3:
			ms = n
		default:
			ms = n / int64Pow10(len(fraction)-3)
		}
	}
	return (m*60+s)*1000 + ms
}

func int64Pow10(n int) int64 {
	v := int64(1)
	for range n {
		v *= 10
	}
	return v
}
