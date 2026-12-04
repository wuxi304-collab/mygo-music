package lyrics

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"musme/internal/music"
)

// A Line is a line of timed lyrics, with its translation if any, and
// any word timings supplied by the source.
type Line struct {
	At              time.Duration
	End             time.Duration
	Text            string
	Translation     string
	Transliteration string
	Singer          string
	Harmony         string
	Words           []Word
}

// A Word is a word of a line, or a character of Chinese or Japanese,
// with when it is sung.
type Word struct {
	Text       string
	Start, End time.Duration
}

var lrcTime = regexp.MustCompile(`\[(\d+):(\d+)(?:[.:](\d+))?\]`)

// parseLRC reads lyrics in the LRC format: a line may carry several times,
// and credits come as lines of their own.
func parseLRC(lrc string) []Line {
	var out []Line
	for _, raw := range strings.Split(lrc, "\n") {
		times := lrcTime.FindAllStringSubmatchIndex(raw, -1)
		if len(times) == 0 {
			continue
		}
		text := strings.TrimSpace(raw[times[len(times)-1][1]:])
		for _, m := range times {
			min, _ := strconv.Atoi(raw[m[2]:m[3]])
			sec, _ := strconv.Atoi(raw[m[4]:m[5]])
			var frac time.Duration
			if m[6] >= 0 {
				f := raw[m[6]:m[7]]
				n, _ := strconv.Atoi(f)
				frac = time.Duration(n) * time.Second
				for range len(f) {
					frac /= 10
				}
			}
			at := time.Duration(min)*time.Minute + time.Duration(sec)*time.Second + frac
			out = append(out, Line{At: at, Text: text})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At < out[j].At })
	return out
}

// Meta says where and how a song's words were read, and why not when they
// were not. It travels beside the lines so the app can say what it found.
type Meta struct {
	Source       string // where the words came from, as a source names it
	Format       string // LRC, QRC, TTML, Enhanced LRC, with or without a translation
	Reason       string // why there are no words, when there are none
	Detail       string // what the source or the parser said, for the log
	Instrumental bool   // the source explicitly reported an instrumental
}

// FromSourceInfo is FromSource with what the source said about its words:
// where they came from, their format, or why there were none.
func FromSourceInfo(l *music.Lyrics) ([]Line, Meta) {
	if l == nil {
		return nil, Meta{Reason: "no lyrics from this source"}
	}
	meta := Meta{Source: l.Source, Format: l.Format, Reason: l.Reason, Instrumental: l.Instrumental}
	if meta.Instrumental && meta.Reason == "" {
		meta.Reason = "instrumental"
	}
	if len(l.Lines) == 0 {
		lines, built := Info(l.LRC, l.Translation)
		if meta.Format == "" {
			meta.Format = built.Format
		}
		if len(lines) == 0 && meta.Reason == "" {
			meta.Reason = "no timed lines"
		}
		return lines, meta
	}
	ms := func(n int64) time.Duration { return time.Duration(n) * time.Millisecond }
	out := make([]Line, 0, len(l.Lines))
	for _, sl := range l.Lines {
		line := Line{At: ms(sl.Start), End: ms(sl.End), Text: strings.TrimSpace(sl.Text), Translation: sl.Translation, Transliteration: sl.Transliteration, Singer: sl.Singer, Harmony: sl.Harmony}
		for _, w := range sl.Words {
			line.Words = append(line.Words, Word{Text: w.Text, Start: ms(w.Start), End: ms(w.End)})
		}
		if line.Text == "" {
			for _, w := range sl.Words {
				line.Text += w.Text
			}
			line.Text = strings.TrimSpace(line.Text)
		}
		if line.Text == "" {
			continue
		}
		out = append(out, line)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At < out[j].At })
	// A line without an end lasts until the next. A line without word
	// timings stays a whole line; only the source can time its words.
	for i := range out {
		l := &out[i]
		if l.End <= l.At {
			l.End = l.At + 6*time.Second
			if i+1 < len(out) {
				l.End = min(l.End, out[i+1].At)
			}
		}
	}
	return out, meta
}

// FromSource makes the lines to show from what a source answers: its own timed
// lines where it has them, else its LRC. The original entry point stays as it
// was for sources and tests that only want the lines.
func FromSource(l *music.Lyrics) []Line {
	lines, _ := FromSourceInfo(l)
	return lines
}

// Info makes the lines to show from LRC text and its translation, saying what
// shape they were read as.
func Info(lrc, translation string) ([]Line, Meta) {
	lines := build(lrc, translation)
	format := "LRC"
	if translation != "" {
		format = "LRC with translation"
	}
	return lines, Meta{Format: format}
}

// Build makes the lines to show from timed lines and their translation.
// Plain LRC has line timings only.
func Build(lrc, translation string) []Line {
	lines, _ := Info(lrc, translation)
	return lines
}

func build(lrc, translation string) []Line {
	var lines []Line
	// Plain bilingual LRC files often repeat a start time for the translated
	// line. Attach it to the original instead of showing two overlapping rows.
	for _, l := range mergeSameTimeTranslations(parseLRC(lrc)) {
		if l.Text != "" {
			lines = append(lines, l)
		}
	}
	for i := range lines {
		end := lines[i].At + 6*time.Second
		if i+1 < len(lines) {
			end = min(end, lines[i+1].At)
		}
		lines[i].End = end
	}
	// Translations go to the line nearest their time.
	for _, t := range parseLRC(translation) {
		if t.Text == "" {
			continue
		}
		best, bestGap := -1, 1500*time.Millisecond
		for i := range lines {
			gap := lines[i].At - t.At
			if gap < 0 {
				gap = -gap
			}
			if gap < bestGap {
				best, bestGap = i, gap
			}
		}
		if best >= 0 && lines[best].Translation == "" {
			lines[best].Translation = t.Text
		}
	}
	return lines
}

// mergeSameTimeTranslations keeps the first line at a timestamp and attaches a
// different second line at the same timestamp as its translation. Identical
// repeats are preserved: they are usually a repeated lyric, not a translation.
func mergeSameTimeTranslations(parsed []Line) []Line {
	out := make([]Line, 0, len(parsed))
	byAt := make(map[time.Duration]int, len(parsed))
	for _, l := range parsed {
		if i, ok := byAt[l.At]; ok {
			if out[i].Translation == "" && l.Text != "" && l.Text != out[i].Text {
				out[i].Translation = l.Text
				continue
			}
		}
		byAt[l.At] = len(out)
		out = append(out, l)
	}
	return out
}

// SpreadWords splits text into words and shares a time range among them.
// It is for explicit synthetic fixtures, not parsing lyrics from a source.
func SpreadWords(text string, start, end time.Duration) []Word {
	var words []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			words = append(words, cur.String())
			cur.Reset()
		}
	}
	for _, r := range text {
		switch {
		case unicode.IsSpace(r):
			if cur.Len() > 0 {
				cur.WriteRune(' ')
				flush()
			}
		case isCJK(r):
			flush()
			words = append(words, string(r))
		default:
			cur.WriteRune(r)
		}
	}
	flush()
	if len(words) == 0 {
		return nil
	}
	total := 0
	for _, w := range words {
		total += utf8.RuneCountInString(strings.TrimSpace(w))
	}
	// Singing takes most of the line, not the pause before the next.
	span := time.Duration(float64(end-start) * 0.85)
	out := make([]Word, len(words))
	at := start
	for i, w := range words {
		d := span * time.Duration(utf8.RuneCountInString(strings.TrimSpace(w))) / time.Duration(max(total, 1))
		out[i] = Word{Text: w, Start: at, End: at + d}
		at += d
	}
	return out
}

func isCJK(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}

// Lang answers "ja" for lyrics in Japanese, any of whose lines has kana,
// and "" for any others, which take the app's language. Their kanji are
// then drawn in a Japanese font along with their kana: in a Chinese app
// they took a Chinese one, heavier and larger than the Japanese font the
// kana fell back to.
func Lang(lines []Line) string {
	for _, l := range lines {
		for _, r := range l.Text {
			if unicode.In(r, unicode.Hiragana, unicode.Katakana) && r != 'ー' && r != '・' {
				return "ja"
			}
		}
	}
	return ""
}

// Index returns the line sung at pos, or -1 before the first.
func Index(lines []Line, pos time.Duration) int {
	i := sort.Search(len(lines), func(i int) bool { return lines[i].At > pos })
	return i - 1
}

// A Quiet is a stretch of a song with nothing sung: its intro, an
// interlude, or its outro.
type Quiet struct {
	From, To time.Duration
}

// Quiets returns the stretches of a song length long, of at least least,
// in which none of lines is sung. Credits, as 作词 and 作曲, are not sung.
func Quiets(lines []Line, length, least time.Duration) []Quiet {
	var out []Quiet
	add := func(from, to time.Duration) {
		if to-from >= least {
			out = append(out, Quiet{from, to})
		}
	}
	at := time.Duration(0)
	sung := false
	for _, l := range lines {
		if IsCredit(l.Text) {
			continue
		}
		add(at, l.At)
		at, sung = max(at, l.End), true
	}
	if sung && length > 0 {
		add(at, length)
	}
	return out
}

// creditNames are what credit lines begin with.
var creditNames = []string{"作词", "作曲", "编曲", "制作", "监制", "混音", "录音", "母带", "和声", "吉他", "贝斯", "鼓", "键盘", "弦乐", "出品", "发行", "OP", "SP", "词", "曲", "Lyrics", "Music", "Composer", "Arranger", "Producer"}

// IsCredit reports whether a line names who made the song, as "作词 :
// 林夕", rather than being sung.
func IsCredit(text string) bool {
	i := strings.IndexAny(text, ":：")
	if i <= 0 || utf8.RuneCountInString(text[:i]) > 12 {
		return false
	}
	head := strings.TrimSpace(text[:i])
	for _, n := range creditNames {
		// A name of one character, as 词, is the whole of the head.
		if head == n || utf8.RuneCountInString(n) > 1 && strings.HasPrefix(head, n) {
			return true
		}
	}
	return false
}
