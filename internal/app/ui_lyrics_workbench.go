package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"musme/internal/lyrics"
	"musme/internal/music"
)

// lyricWorkbenchState is data, not a view: it survives builds without holding
// Contexts, elements, or painter parts. SourceLines always keep their original
// timestamps. Lines are the editable draft; calibration and offset are preview
// transforms and are never folded back into SourceLines.
type lyricWorkbenchState struct {
	Open            bool   `json:"-"`
	Track           string `json:"track"`
	Loaded          bool   `json:"loaded"`
	Locked          bool   `json:"locked"`
	Applied         bool   `json:"applied"`
	Modified        bool   `json:"modified"`
	Preview         bool   `json:"preview"`
	Busy            bool   `json:"-"`
	VersionMismatch bool   `json:"versionMismatch,omitempty"`

	SourceLines     []lyrics.Line     `json:"sourceLines"`
	Lines           []lyrics.Line     `json:"lines"`
	Plain           string            `json:"plain,omitempty"`
	Meta            lyrics.Meta       `json:"meta"`
	SourceMeta      lyrics.Meta       `json:"sourceMeta,omitempty"`
	ImportedPath    string            `json:"importedPath,omitempty"`
	Provenance      map[string]string `json:"provenance,omitempty"`
	OffsetMS        int64
	InitialOffsetMS int64 `json:"initialOffsetMs,omitempty"`
	Calibration     map[int]time.Duration

	Selected int                   `json:"-"`
	Layer    lyricWorkbenchLayer   `json:"-"`
	EditText string                `json:"-"`
	Message  string                `json:"-"`
	Error    string                `json:"-"`
	List     ui.ListState          `json:"-"`
	Scroll   ui.ScrollState        `json:"-"`
	Gen      uint64                `json:"-"`
	Pending  *lyricWorkbenchImport `json:"-"`
}

type lyricWorkbenchLayer uint8

const (
	lyricLayerOriginal lyricWorkbenchLayer = iota
	lyricLayerTranslation
	lyricLayerTransliteration
)

var lyricWorkbenchTimedShape = regexp.MustCompile(`(?m)^\s*(?:\[[^\]]*[:][^\]]*\]|\[\d+,\d+\]|<[^!][^>]*>)`)

type lyricWorkbenchImport struct {
	Lines []lyrics.Line
	Plain string
	Meta  lyrics.Meta
	Path  string
}

// lyricWorkbenchDocument is the explicit Save Draft format. It deliberately
// contains no UI state. Loading a draft never unlocks or applies it.
type lyricWorkbenchDocument struct {
	Track           string                `json:"track"`
	Locked          bool                  `json:"locked"`
	VersionMismatch bool                  `json:"versionMismatch,omitempty"`
	SourceLines     []lyrics.Line         `json:"sourceLines"`
	Lines           []lyrics.Line         `json:"lines"`
	Plain           string                `json:"plain,omitempty"`
	Meta            lyrics.Meta           `json:"meta"`
	SourceMeta      lyrics.Meta           `json:"sourceMeta,omitempty"`
	ImportedPath    string                `json:"importedPath,omitempty"`
	Provenance      map[string]string     `json:"provenance,omitempty"`
	OffsetMS        int64                 `json:"offsetMs,omitempty"`
	InitialOffsetMS int64                 `json:"initialOffsetMs,omitempty"`
	Calibration     map[int]time.Duration `json:"calibration,omitempty"`
}

var pickLyricWorkbenchFile = func(a *app) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: a.win, Title: T("Import Lyrics"), ButtonLabel: T("Import"),
		DefaultPath: userDataDir("lyrics-workbench"),
		Filters:     []mygo.FileFilter{{Name: T("Lyrics files"), Extensions: []string{"lrc", "qrc", "ttml", "xml"}}},
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

var saveLyricWorkbenchFile = func(a *app, name string) (string, error) {
	return mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent: a.win, Title: T("Export Lyrics"), ButtonLabel: T("Export"),
		DefaultPath:       filepath.Join(userDataDir("lyrics-workbench"), name),
		Filters:           []mygo.FileFilter{{Name: T("LRC files"), Extensions: []string{"lrc"}}},
		CreateDirectories: true,
	})
}

// bindWorkbenchSource adopts a track once. An unlocked, unmodified playback may
// follow a later source load; locked lyrics and edits are never overwritten.
func (a *app) bindWorkbenchSource(w *lyricWorkbenchState, lines []lyrics.Line, meta lyrics.Meta, loaded bool) {
	key := a.currentLyricTrackKey()
	if w.Track != key {
		gen := w.Gen + 1
		*w = lyricWorkbenchState{Track: key, Loaded: loaded, Locked: true,
			SourceLines: cloneLyricLines(lines), Lines: cloneLyricLines(lines),
			Meta: meta, SourceMeta: meta, OffsetMS: a.settings.LyricOffset, InitialOffsetMS: a.settings.LyricOffset,
			Provenance: workbenchProvenance(meta), Calibration: map[int]time.Duration{},
			Layer: lyricLayerOriginal}
		w.Gen = gen
		w.selectLine(0)
		return
	}
	if !w.Loaded && loaded {
		w.Loaded, w.Locked = true, true
		w.SourceLines, w.Lines = cloneLyricLines(lines), cloneLyricLines(lines)
		w.Meta, w.SourceMeta = meta, meta
		w.Provenance = workbenchProvenance(meta)
		w.selectLine(w.Selected)
	}
	if loaded && !w.Locked && !w.Modified && !equalLyricLines(w.SourceLines, lines) {
		w.SourceLines, w.Lines = cloneLyricLines(lines), cloneLyricLines(lines)
		w.Meta, w.SourceMeta = meta, meta
		w.Provenance, w.ImportedPath = workbenchProvenance(meta), ""
		w.Calibration = map[int]time.Duration{}
		w.selectLine(w.Selected)
	}
}

func workbenchProvenance(meta lyrics.Meta) map[string]string {
	p := map[string]string{"original": valueOrNotReported(meta.Source), "format": valueOrNotReported(meta.Format)}
	if meta.Detail != "" {
		p["detail"] = meta.Detail
	}
	if meta.Reason != "" {
		p["reason"] = meta.Reason
	}
	return p
}

func equalLyricLines(a, b []lyrics.Line) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].At != b[i].At || a[i].End != b[i].End || a[i].Text != b[i].Text ||
			a[i].Translation != b[i].Translation || a[i].Transliteration != b[i].Transliteration ||
			a[i].Singer != b[i].Singer || a[i].Harmony != b[i].Harmony || !slices.Equal(a[i].Words, b[i].Words) {
			return false
		}
	}
	return true
}

func (w *lyricWorkbenchState) selectLine(i int) {
	if len(w.Lines) == 0 {
		w.Selected, w.EditText = 0, w.Plain
		return
	}
	w.Selected = min(max(i, 0), len(w.Lines)-1)
	w.EditText = w.layerText(w.Selected, w.Layer)
}

func (w *lyricWorkbenchState) layerText(i int, layer lyricWorkbenchLayer) string {
	if i < 0 || i >= len(w.Lines) {
		return ""
	}
	switch layer {
	case lyricLayerTranslation:
		return w.Lines[i].Translation
	case lyricLayerTransliteration:
		return w.Lines[i].Transliteration
	default:
		return w.Lines[i].Text
	}
}

func (w *lyricWorkbenchState) selectLayer(layer lyricWorkbenchLayer) {
	w.Layer = layer
	w.EditText = w.layerText(w.Selected, layer)
}

// editSelected changes only the draft. Editing original words clears their
// word timings, since sourced word timings would no longer describe the text.
func (w *lyricWorkbenchState) editSelected(text string) bool {
	if len(w.Lines) == 0 {
		if w.Plain == text {
			return false
		}
		w.Plain, w.Modified, w.Applied = text, true, false
		w.EditText = text
		return true
	}
	i := w.Selected
	line := &w.Lines[i]
	switch w.Layer {
	case lyricLayerTranslation:
		if line.Translation == text {
			return false
		}
		line.Translation = text
	case lyricLayerTransliteration:
		if line.Transliteration == text {
			return false
		}
		line.Transliteration = text
	default:
		if line.Text == text {
			return false
		}
		line.Text, line.Words = text, nil
	}
	w.EditText, w.Modified, w.Applied = text, true, false
	if w.Provenance == nil {
		w.Provenance = map[string]string{}
	}
	switch w.Layer {
	case lyricLayerTranslation:
		w.Provenance["translationEdit"] = "Workbench draft"
	case lyricLayerTransliteration:
		w.Provenance["transliterationEdit"] = "Workbench draft"
	default:
		w.Provenance["originalEdit"] = "Workbench draft"
	}
	return true
}

func (w *lyricWorkbenchState) undo() bool {
	if len(w.Calibration) == 0 && w.OffsetMS == w.InitialOffsetMS && !w.Modified {
		return false
	}
	w.Lines = cloneLyricLines(w.SourceLines)
	w.Calibration = map[int]time.Duration{}
	w.OffsetMS, w.Modified, w.Applied = w.InitialOffsetMS, false, false
	w.EditText = w.layerText(w.Selected, w.Layer)
	return true
}

// calibratedLines applies only per-line timing. It returns a copy and keeps
// lines ordered, which lyrics.Index requires. Calibration is bounded by the
// neighbouring source lines rather than inventing a reordered song.
func (w *lyricWorkbenchState) calibratedLines() []lyrics.Line {
	out := cloneLyricLines(w.Lines)
	for i := range out {
		delta, ok := w.Calibration[i]
		if !ok || delta == 0 {
			continue
		}
		out[i].At += delta
		out[i].End += delta
		for j := range out[i].Words {
			out[i].Words[j].Start += delta
			out[i].Words[j].End += delta
		}
	}
	slices.SortStableFunc(out, func(a, b lyrics.Line) int {
		if a.At < b.At {
			return -1
		}
		if a.At > b.At {
			return 1
		}
		return 0
	})
	return out
}

func (w *lyricWorkbenchState) effectiveLines() []lyrics.Line {
	return lyrics.Shift(w.calibratedLines(), time.Duration(w.OffsetMS)*time.Millisecond)
}

func (w *lyricWorkbenchState) setOffset(ms int64) {
	w.OffsetMS = min(max(ms, -30000), 30000)
	w.Applied = false
}

func (w *lyricWorkbenchState) calibrateLine(at time.Duration) bool {
	i := w.Selected
	if i < 0 || i >= len(w.SourceLines) || at < 0 {
		return false
	}
	offset := time.Duration(w.OffsetMS) * time.Millisecond
	if i > 0 {
		at = max(at, w.SourceLines[i-1].At+offset)
	}
	if i+1 < len(w.SourceLines) {
		at = min(at, w.SourceLines[i+1].At+offset)
	}
	delta := at - offset - w.SourceLines[i].At
	if delta == 0 {
		delete(w.Calibration, i)
	} else {
		w.Calibration[i] = delta
	}
	w.Applied = false
	return true
}

// previewLines is the Now Playing projection. The existing lyric clock applies
// the global offset, so this projection includes per-line calibration only.
func (w *lyricWorkbenchState) previewLines() []lyrics.Line {
	if !w.Preview || len(w.Lines) == 0 {
		return nil
	}
	return w.calibratedLines()
}

func (a *app) applyLyricWorkbench(w *lyricWorkbenchState) error {
	if w.Track != a.currentLyricTrackKey() {
		return errors.New("lyrics workbench belongs to another track")
	}
	if w.Locked {
		return errors.New("lyrics are locked")
	}
	if !w.Loaded || len(w.Lines) == 0 {
		return errors.New("no timed lyrics to apply")
	}
	lines := w.calibratedLines()
	a.setListenerLyrics(lines, w.Meta)
	w.SourceLines, w.Lines = cloneLyricLines(lines), cloneLyricLines(lines)
	w.Calibration = map[int]time.Duration{}
	w.Modified, w.Applied, w.Preview = false, true, false
	w.Message = T("Applied to this playback. Automatic enrichment will not replace this track's lyric choice for this app session. No audio tags or sidecars were written.")
	return nil
}

// applyImportedLyrics is the explicit unlock/replace choice. Automatic source
// refreshes and ordinary Apply cannot get past the lock.
func (a *app) applyImportedLyrics(w *lyricWorkbenchState, imported *lyricWorkbenchImport) error {
	if imported == nil || w.Track != a.currentLyricTrackKey() {
		return errors.New("import belongs to another track")
	}
	if len(imported.Lines) == 0 {
		return errors.New("plain lyrics have no timestamps to apply")
	}
	w.Locked = false
	w.SourceLines, w.Lines = cloneLyricLines(imported.Lines), cloneLyricLines(imported.Lines)
	w.Plain, w.Meta, w.ImportedPath = imported.Plain, imported.Meta, imported.Path
	w.Provenance = workbenchProvenance(imported.Meta)
	if w.SourceMeta.Source != "" {
		w.Provenance["replacedSource"] = w.SourceMeta.Source
	}
	if w.SourceMeta.Format != "" {
		w.Provenance["replacedFormat"] = w.SourceMeta.Format
	}
	w.Provenance["importedPath"] = imported.Path
	w.OffsetMS, w.InitialOffsetMS, w.Calibration = 0, 0, map[int]time.Duration{}
	w.Pending, w.Modified, w.Preview = nil, false, false
	w.selectLine(0)
	return a.applyLyricWorkbench(w)
}

// keepImportedDraft leaves the player's locked lyrics untouched.
func (w *lyricWorkbenchState) keepImportedDraft(imported *lyricWorkbenchImport) {
	w.Lines, w.Plain = cloneLyricLines(imported.Lines), imported.Plain
	w.Meta, w.ImportedPath = imported.Meta, imported.Path
	if w.Provenance == nil {
		w.Provenance = map[string]string{}
	}
	w.Provenance["draftImport"] = imported.Path
	w.Pending, w.Modified, w.Preview = nil, true, true
	w.selectLine(0)
}

// parseWorkbenchImport uses the package's existing timed, TTML, and LRC
// routines. Untimed text remains Plain: it is not assigned invented timestamps.
func valueOrError(s string) string {
	if s == "" {
		return "no timed paragraphs"
	}
	return s
}

func parseWorkbenchImport(path string, data []byte) (*lyricWorkbenchImport, error) {
	text := strings.TrimPrefix(string(data), "\xef\xbb\xbf")
	name := filepath.Base(path)
	ext := strings.ToLower(filepath.Ext(path))
	var parsed *music.Lyrics
	var meta lyrics.Meta
	var ok bool
	xmlInput := ext == ".ttml" || ext == ".xml" || strings.HasPrefix(strings.TrimSpace(text), "<")
	if xmlInput {
		parsed, meta, ok = lyrics.ParseTTMLInfo(text)
		if !ok {
			return nil, fmt.Errorf("TTML: %s", valueOrError(meta.Reason))
		}
	}
	if !ok {
		parsed, meta, ok = lyrics.ParseTimedInfo(text)
	}
	if !ok {
		plainLines, plainMeta := lyrics.Info(text, "")
		parsed = &music.Lyrics{LRC: text}
		meta = plainMeta
		if len(plainLines) == 0 {
			if strings.TrimSpace(text) == "" {
				return nil, errors.New("the lyrics file is empty")
			}
			if lyricWorkbenchTimedShape.MatchString(text) {
				return nil, fmt.Errorf("timed lyrics: %s", valueOrError(meta.Reason))
			}
			return &lyricWorkbenchImport{Plain: text, Meta: lyrics.Meta{Source: name, Format: "Plain text", Detail: meta.Reason}, Path: path}, nil
		}
	}
	parsed.Source = name
	lines, fromSource := lyrics.FromSourceInfo(parsed)
	if fromSource.Format == "" {
		fromSource.Format = meta.Format
	}
	fromSource.Source, fromSource.Detail = name, meta.Detail
	if len(lines) == 0 {
		return nil, errors.New("no timed lyrics could be read")
	}
	return &lyricWorkbenchImport{Lines: lines, Meta: fromSource, Path: path}, nil
}

func (a *app) importLyricWorkbench(w *lyricWorkbenchState) {
	if w.Busy || w.Track != a.currentLyricTrackKey() {
		return
	}
	w.Busy, w.Error, w.Message = true, "", ""
	w.Gen++
	gen, track := w.Gen, w.Track
	go func() {
		path, err := pickLyricWorkbenchFile(a)
		var imported *lyricWorkbenchImport
		if err == nil && path != "" {
			var data []byte
			data, err = os.ReadFile(path)
			if err == nil {
				imported, err = parseWorkbenchImport(path, data)
			}
		}
		a.post(func() {
			if gen != w.Gen || track != w.Track || track != a.currentLyricTrackKey() {
				return
			}
			w.Busy = false
			if err != nil {
				log.Printf("importing lyrics: %v", err)
				w.Error = T("Couldn't import these lyrics. Try another file.")
				return
			}
			if path == "" {
				return
			}
			w.Pending, w.Error = imported, ""
		})
	}()
}

// workbenchStatus distinguishes an explicit instrumental, untimed text,
// synced/word timing, partial layers, a user-reported version mismatch, and a
// failed lookup. It never turns an empty or failed response into lyrics.
func workbenchStatus(w *lyricWorkbenchState, loaded bool) string {
	if !loaded {
		return T("Not checked")
	}
	if w.VersionMismatch {
		return T("Version mismatch")
	}
	if w.Meta.Instrumental || strings.EqualFold(strings.TrimSpace(w.Meta.Reason), "instrumental") {
		return T("Instrumental")
	}
	if len(w.Lines) == 0 {
		if w.Plain != "" {
			return T("Plain lyrics")
		}
		switch w.Meta.Reason {
		case "", "no lyrics from this source", "the source answered no lyrics", "no timed lines", "no lyrics beside the file or in its tags":
			return T("No lyrics found")
		case "source has no lyrics":
			return T("This source does not provide lyrics")
		default:
			return T("Lyrics lookup failed")
		}
	}
	words, partial := 0, false
	translated, transliterated := false, false
	for _, line := range w.Lines {
		if len(line.Words) > 0 {
			words++
		}
		translated = translated || line.Translation != ""
		transliterated = transliterated || line.Transliteration != ""
	}
	// Missing optional layers are not partial lyrics. A layer that is present
	// on some lines but absent on others is.
	for _, line := range w.Lines {
		if translated && line.Translation == "" || transliterated && line.Transliteration == "" {
			partial = true
		}
	}
	if words == len(w.Lines) {
		return T("Word-by-word lyrics")
	}
	if words > 0 || partial {
		return T("Partial lyrics")
	}
	return T("Synced lyrics")
}

func workbenchExportName(track, title string) string {
	name := strings.TrimSpace(title)
	if name == "" {
		name = track
	}
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, name)
	name = strings.Trim(name, ". ")
	if name == "" {
		name = "lyrics"
	}
	return name + ".lrc"
}

func (a *app) exportLyricWorkbench(w *lyricWorkbenchState) {
	if w.Busy || w.Track != a.currentLyricTrackKey() || len(w.Lines) == 0 {
		return
	}
	lines := w.effectiveLines()
	originalLines := cloneLyricLines(lines)
	for i := range originalLines {
		originalLines[i].Transliteration = ""
	}
	original, err := lyrics.EncodeLRC(originalLines)
	if err != nil {
		log.Printf("encoding lyrics export: %v", err)
		w.Error = T("Couldn't export these lyrics. Please try again.")
		return
	}
	files := []lyricWorkbenchExport{{Name: "original", Data: original}}
	transliteration := cloneLyricLines(lines)
	hasTransliteration := false
	for i := range transliteration {
		transliteration[i].Text, transliteration[i].Translation, transliteration[i].Transliteration = lines[i].Transliteration, "", ""
		transliteration[i].Words = nil
		transliteration[i].Singer, transliteration[i].Harmony = "", ""
		hasTransliteration = hasTransliteration || transliteration[i].Text != ""
	}
	// LRC has no transliteration field. Export that layer beside the chosen
	// original/translation file, omitting empty rows rather than inventing text.
	if hasTransliteration {
		transliteration = slices.DeleteFunc(transliteration, func(l lyrics.Line) bool { return l.Text == "" })
		text, e := lyrics.EncodeLRC(transliteration)
		if e != nil {
			log.Printf("encoding transliteration export: %v", e)
			w.Error = T("Couldn't export these lyrics. Please try again.")
			return
		}
		files = append(files, lyricWorkbenchExport{Name: "transliteration", Data: text})
	}
	tr := a.pl.Current()
	name := workbenchExportName(w.Track, tr.Name)
	w.Busy, w.Error, w.Message = true, "", ""
	w.Gen++
	gen, track := w.Gen, w.Track
	go func() {
		path, e := saveLyricWorkbenchFile(a, name)
		if e == nil && path != "" {
			base := strings.TrimSuffix(path, filepath.Ext(path))
			paths := make([]string, len(files))
			for i := range files {
				paths[i] = path
				if files[i].Name != "original" {
					paths[i] = base + "_" + files[i].Name + ".lrc"
				}
				if _, statErr := os.Stat(paths[i]); statErr == nil {
					e = fmt.Errorf("%s already exists", filepath.Base(paths[i]))
					break
				} else if !os.IsNotExist(statErr) {
					e = statErr
					break
				}
			}
			if e == nil {
				if e = os.MkdirAll(filepath.Dir(path), 0o700); e == nil {
					for i := range files {
						if e = os.WriteFile(paths[i], []byte(files[i].Data), 0o600); e != nil {
							break
						}
					}
				}
			}
		}
		a.post(func() {
			if gen != w.Gen || track != w.Track {
				return
			}
			w.Busy = false
			if e != nil {
				log.Printf("saving lyrics export: %v", e)
				w.Error = T("Couldn't export these lyrics. Please try again.")
			} else if path != "" {
				w.Message = T("Lyrics exported. Audio tags and source sidecars were not changed.")
			}
		})
	}()
}

type lyricWorkbenchExport struct{ Name, Data string }

func lyricWorkbenchDraftPath(track string) string {
	sum := sha256.Sum256([]byte(track))
	return filepath.Join(userDataDir("lyrics-workbench"), "draft-"+hex.EncodeToString(sum[:16])+".json")
}

func (w *lyricWorkbenchState) document() lyricWorkbenchDocument {
	return lyricWorkbenchDocument{Track: w.Track, Locked: w.Locked, VersionMismatch: w.VersionMismatch,
		SourceLines: w.SourceLines, Lines: w.Lines, Plain: w.Plain, Meta: w.Meta, SourceMeta: w.SourceMeta,
		ImportedPath: w.ImportedPath, Provenance: w.Provenance, OffsetMS: w.OffsetMS, InitialOffsetMS: w.InitialOffsetMS, Calibration: w.Calibration}
}

func (a *app) saveLyricWorkbenchDraft(w *lyricWorkbenchState) {
	if w.Busy || w.Track != a.currentLyricTrackKey() {
		return
	}
	doc := w.document()
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		log.Printf("preparing lyrics draft: %v", err)
		w.Error = T("Couldn't save your lyric draft. Please try again.")
		return
	}
	path := lyricWorkbenchDraftPath(w.Track)
	w.Busy, w.Error = true, ""
	w.Gen++
	gen, track := w.Gen, w.Track
	go func() {
		err := writeLyricWorkbenchFile(path, data)
		a.post(func() {
			if gen != w.Gen || track != w.Track {
				return
			}
			w.Busy = false
			if err != nil {
				log.Printf("saving lyrics draft: %v", err)
				w.Error = T("Couldn't save your lyric draft. Please try again.")
			} else {
				w.Message = T("Draft saved for this song.")
			}
		})
	}()
}

func writeLyricWorkbenchFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".lyrics-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Close()
	} else {
		f.Close()
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func (a *app) loadLyricWorkbenchDraft(w *lyricWorkbenchState) {
	if w.Busy || w.Track != a.currentLyricTrackKey() {
		return
	}
	path := lyricWorkbenchDraftPath(w.Track)
	w.Busy, w.Error = true, ""
	w.Gen++
	gen, track := w.Gen, w.Track
	go func() {
		data, err := os.ReadFile(path)
		var doc lyricWorkbenchDocument
		if err == nil {
			err = json.Unmarshal(data, &doc)
		}
		if err == nil && doc.Track != track {
			err = errors.New("draft belongs to another track")
		}
		a.post(func() {
			if gen != w.Gen || track != w.Track {
				return
			}
			w.Busy = false
			if err != nil {
				log.Printf("loading lyrics draft: %v", err)
				w.Error = T("Couldn't load the saved draft for this song.")
				return
			}
			w.Locked, w.VersionMismatch = doc.Locked, doc.VersionMismatch
			w.SourceLines, w.Lines = cloneLyricLines(doc.SourceLines), cloneLyricLines(doc.Lines)
			w.Plain, w.Meta, w.SourceMeta = doc.Plain, doc.Meta, doc.SourceMeta
			w.ImportedPath, w.Provenance = doc.ImportedPath, doc.Provenance
			w.OffsetMS, w.Calibration = doc.OffsetMS, doc.Calibration
			if w.Calibration == nil {
				w.Calibration = map[int]time.Duration{}
			}
			w.Loaded, w.Modified, w.Applied, w.Preview = true, true, false, false
			w.selectLine(w.Selected)
			w.Message = T("Draft loaded. Review it before applying.")
		})
	}()
}

// desktopLyricsToggle puts the floating words on the desktop, or takes them
// away. It is quiet like the other header tools, copper while on.
func (a *app) desktopLyricsToggle(c *ui.Context, color ui.Color) {
	on := a.settings.DesktopLyrics
	b := ui.ButtonBase(c.Key("desktop-lyrics-toggle")).Size(28, 28).Center().Radius(radiusControl).
		FocusRing(false).Label(T("Desktop Lyrics")).Tooltip(T("Desktop Lyrics"))
	fg := color.Alpha(0.55)
	if on {
		fg = cinemaCopper
	}
	if b.Hovered() {
		b.Background(color.Alpha(0.07))
	}
	b.Children(func() {
		ui.Icon(c, iconLaptop).Size(15, 15).TextColor(fg)
	})
	if b.Clicked() {
		a.setDesktopLyrics(!on)
	}
}

// lyricWorkbenchButton is a quiet header action: words in the view's ink, a
// soft wash under the pointer, rather than the default button's light plate
// standing out over the dark Now Playing stage.
func (a *app) lyricWorkbenchButton(c *ui.Context) {
	b := ui.ButtonBase(c.Key("lyrics-workbench")).Padding(4, 8).Radius(radiusControl).
		AlignItems(ui.Center).FocusRing(false).Label(T("Lyrics Workbench")).Tooltip(T("Lyrics Workbench"))
	fg := white.Alpha(0.55)
	if b.Hovered() {
		fg = white.Alpha(0.92)
		b.Background(white.Alpha(0.07))
	}
	b.TextColor(fg)
	b.Children(func() {
		ui.Text(c, T("Lyrics Workbench")).FontSize(typeCaption).FontWeight(weightSemibold).TextColor(fg)
	})
	if b.Clicked() {
		a.lyricWorkbench.Open = true
	}
}

func (a *app) lyricWorkbenchDialog(c *ui.Context) {
	w := &a.lyricWorkbench
	lines, loaded := a.pl.Lyrics()
	a.bindWorkbenchSource(w, lines, a.pl.LyricsInfo(), loaded)
	_, h := c.Size()
	ui.DialogBase(c.Key("lyrics-workbench-dialog"), &w.Open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.4))
		panel.Width(960).MaxWidth(1120).MaxHeight(max(360, h-48)).Padding(20).Radius(18).Gap(12).
			Background(a.pal.bg).Border(1, a.pal.hairline).Shadow(0, 24, 60, -12, ui.RGBA(0, 0, 0, 0.4))
		a.lyricWorkbenchContents(c, w, loaded, h-88)
	})
}

// lyricWorkbenchContents is separate so behavior tests can construct state
// directly, without adding a field to app or opening a modal.
func (a *app) lyricWorkbenchContents(c *ui.Context, w *lyricWorkbenchState, loaded bool, height float32) {
	p := a.pal
	ui.Row(c.Key("workbench-head")).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, T("Lyrics Workbench")).FontSize(18).FontWeight(700)
			ui.Text(c, workbenchStatus(w, loaded)).FontSize(11.5).TextColor(p.muted)
		})
		if w.Locked {
			ui.Text(c, T("Locked")).FontSize(11).FontWeight(700).TextColor(p.warning)
		}
		if ui.Button(c.Key("workbench-close"), T("Close")).Clicked() {
			w.Open = false
		}
	})
	ui.Row(c.Key("workbench-actions")).Wrap().Gap(6).Children(func() {
		for _, action := range []struct {
			key, label string
			run        func()
		}{
			{"workbench-import", T("Import"), func() { a.importLyricWorkbench(w) }},
			{"workbench-export", T("Export"), func() { a.exportLyricWorkbench(w) }},
			{"workbench-save-draft", T("Save Draft"), func() { a.saveLyricWorkbenchDraft(w) }},
			{"workbench-load-draft", T("Load Draft"), func() { a.loadLyricWorkbenchDraft(w) }},
		} {
			b := ui.Button(c.Key(action.key), action.label)
			if w.Busy {
				b.Disabled(true)
			}
			if b.Clicked() {
				action.run()
			}
		}
		ui.Spacer(c)
		if ui.Button(c.Key("workbench-preview"), T("Preview")).Clicked() {
			w.Preview = !w.Preview
		}
	})
	ui.Text(c, T("Edits stay in a draft. Apply changes only this playback; export writes only the files you choose.")).FontSize(11).TextColor(p.muted)
	if w.Error != "" {
		ui.Text(c.Key("workbench-error"), w.Error).FontSize(11.5).TextColor(p.danger)
	}
	if w.Message != "" {
		ui.Text(c.Key("workbench-message"), w.Message).FontSize(11.5).TextColor(p.success)
	}
	if w.Pending != nil {
		a.lyricWorkbenchImportChoice(c, w)
	}
	ui.Row(c.Key("workbench-body")).Grow(1).Basis(0).MinHeight(0).Gap(14).Children(func() {
		ui.Column(c.Key("workbench-lines")).Width(250).Grow(1).Basis(0).MinHeight(0).Gap(6).Children(func() {
			ui.Text(c, T("Lines")).FontSize(12).FontWeight(700)
			if len(w.Lines) == 0 {
				ui.Text(c, T("No timed lines. Import timed lyrics or edit plain text without inventing timestamps.")).FontSize(12).TextColor(p.muted)
			} else {
				w.List.Key = func(i int) any { return i }
				ui.List(c.Key("workbench-line-list"), &w.List, len(w.Lines), func(i int) {
					line := w.Lines[i]
					row := ui.ButtonBase(c.Key(i)).Padding(8, 10).Radius(8).FocusRing(false).
						Label(Tf("Line %d", i+1)).Description(lyricWorkbenchTimeText(line.At))
					if i == w.Selected {
						row.Background(p.selection)
					} else if row.Hovered() {
						row.Background(p.hover)
					}
					row.Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
							ui.Text(c, lyricWorkbenchTimeText(line.At)).FontSize(10.5).FontFeatures("tnum").TextColor(p.muted)
							ui.Text(c, line.Text).FontSize(12).SingleLine()
						})
					})
					if row.Clicked() {
						w.selectLine(i)
					}
				}).Grow(1).Padding(2).Gap(2)
				if len(w.Lines) > 0 {
					w.List.ScrollIntoView(w.Selected)
				}
			}
		})
		ui.Column(c.Key("workbench-editor")).Grow(1).Basis(0).MinWidth(0).Gap(8).Children(func() {
			if len(w.Lines) > 0 {
				ui.Row(c).Gap(6).Children(func() {
					for _, layer := range []struct {
						key   string
						layer lyricWorkbenchLayer
						label string
					}{
						{"layer-original", lyricLayerOriginal, T("Original")}, {"layer-translation", lyricLayerTranslation, T("Translation")}, {"layer-transliteration", lyricLayerTransliteration, T("Transliteration")},
					} {
						if ui.Button(c.Key(layer.key), layer.label).Clicked() {
							w.selectLayer(layer.layer)
						}
					}
					ui.Spacer(c)
					ui.Text(c, lyricWorkbenchTimeText(w.Lines[w.Selected].At)).FontSize(11).FontFeatures("tnum").TextColor(p.muted)
				})
			}
			editor := ui.TextArea(c.Key("workbench-editor-text"), &w.EditText).Label(T("Lyric text")).MinHeight(72)
			if editor.Changed() {
				w.editSelected(w.EditText)
			}
			ui.Row(c.Key("workbench-calibration")).Wrap().Gap(6).Children(func() {
				if ui.Button(c.Key("offset-less"), T("−100 ms")).Clicked() {
					w.setOffset(w.OffsetMS - 100)
				}
				ui.Text(c, Tf("Line offset: %+d ms", w.OffsetMS)).FontSize(12).FontFeatures("tnum").AlignSelf(ui.Center)
				if ui.Button(c.Key("offset-more"), T("+100 ms")).Clicked() {
					w.setOffset(w.OffsetMS + 100)
				}
				if ui.Button(c.Key("offset-reset"), T("Reset Offset")).Clicked() {
					w.setOffset(0)
				}
				calibrate := ui.Button(c.Key("calibrate-line"), T("Calibrate Line to Playhead"))
				if len(w.Lines) == 0 {
					calibrate.Disabled(true)
				}
				if calibrate.Clicked() {
					w.calibrateLine(a.pl.Position())
				}
				if delta, ok := w.Calibration[w.Selected]; ok {
					if ui.Button(c.Key("reset-line"), T("Reset Line Timing")).Clicked() {
						delete(w.Calibration, w.Selected)
						w.Applied = false
					}
					ui.Text(c, Tf("Line adjustment: %+d ms", delta/time.Millisecond)).FontSize(11).TextColor(p.muted)
				}
			})
			ui.Row(c).Gap(8).Children(func() {
				version := ui.Checkbox(c.Key("version-mismatch"), &w.VersionMismatch, T("Different audio version"))
				if version.Changed() {
					w.Applied = false
				}
				ui.Text(c, clock(a.pl.Position())).FontSize(11).FontFeatures("tnum").TextColor(p.muted)
			})
			a.lyricWorkbenchPreview(c, w, height)
			ui.Row(c.Key("workbench-footer")).Wrap().Gap(6).Children(func() {
				if ui.Button(c.Key("workbench-undo"), T("Reset Draft")).Clicked() {
					w.undo()
				}
				apply := ui.Button(c.Key("workbench-apply"), T("Apply to This Playback"))
				if w.Locked || len(w.Lines) == 0 || w.Busy {
					apply.Disabled(true)
				}
				if apply.Clicked() {
					if err := a.applyLyricWorkbench(w); err != nil {
						log.Printf("applying lyrics draft: %v", err)
						w.Error = T("Couldn't apply these lyrics. Review the draft and try again.")
					}
				}
				unlock := ui.Button(c.Key("workbench-unlock"), T("Unlock for Editing"))
				if !w.Locked || w.Busy {
					unlock.Disabled(true)
				}
				if unlock.Clicked() {
					w.Locked = false
					w.Message = T("Unlocked for this playback. Source files remain unchanged.")
				}
			})
			ui.Text(c, T("Source and parser provenance")).FontSize(11).FontWeight(700).TextColor(p.muted)
			a.lyricDetails(c, w.Meta, p.text, p.muted, p.hover)
		})
	})
}

func lyricWorkbenchTimeText(at time.Duration) string {
	sign := ""
	if at < 0 {
		sign, at = "-", -at
	}
	return fmt.Sprintf("%s%02d:%02d.%03d", sign, int64(at/time.Minute), int64(at/time.Second%60), int64(at/time.Millisecond%1000))
}

func (a *app) lyricWorkbenchImportChoice(c *ui.Context, w *lyricWorkbenchState) {
	p := a.pal
	pending := w.Pending
	ui.Column(c.Key("workbench-import-choice")).Padding(10).Radius(10).Background(p.hover).Gap(6).Children(func() {
		ui.Text(c, T("Imported lyrics are ready. Locked lyrics will not be replaced automatically.")).FontSize(12).FontWeight(600)
		ui.Text(c, pending.Path).FontSize(10.5).TextColor(p.muted).SingleLine()
		ui.Row(c).Gap(6).Children(func() {
			if ui.Button(c.Key("import-keep-draft"), T("Keep Import as Draft")).Clicked() {
				w.keepImportedDraft(pending)
			}
			replace := ui.Button(c.Key("import-replace"), T("Unlock and Replace"))
			if len(pending.Lines) == 0 {
				replace.Disabled(true).Description(T("Plain lyrics have no timestamps to apply"))
			}
			if replace.Clicked() {
				if err := a.applyImportedLyrics(w, pending); err != nil {
					log.Printf("applying imported lyrics: %v", err)
					w.Error = T("Couldn't apply these lyrics. Review the import and try again.")
				}
			}
			if ui.Button(c.Key("import-cancel"), T("Cancel Import")).Clicked() {
				w.Pending = nil
			}
		})
	})
}

func (a *app) lyricWorkbenchPreview(c *ui.Context, w *lyricWorkbenchState, height float32) {
	p := a.pal
	lines := w.effectiveLines()
	position := a.pl.Position()
	lyricPosition := position - time.Duration(w.OffsetMS)*time.Millisecond
	cur := lyrics.Index(lines, lyricPosition)
	ui.Column(c.Key("workbench-preview-pane")).Grow(1).Basis(0).MinHeight(100).Gap(5).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("Timestamp Preview")).FontSize(12).FontWeight(700).Grow(1)
			ui.Text(c, clock(position)).FontSize(11).FontFeatures("tnum").TextColor(p.muted)
		})
		ui.Scroll(c.Key("workbench-preview-scroll")).TrackScroll(&w.Scroll).Grow(1).Basis(0).MinHeight(80).MaxHeight(max(100, height*0.32)).Gap(3).Children(func() {
			if len(lines) == 0 {
				ui.Text(c, workbenchStatus(w, w.Loaded)).FontSize(12).TextColor(p.muted)
			}
			for i, line := range lines {
				row := ui.ButtonBase(c.Key(i)).Padding(6, 8).Radius(6).FocusRing(false).
					Label(Tf("Preview line %d", i+1)).Description(lyricWorkbenchTimeText(line.At))
				if i == cur {
					row.Background(p.selection)
				}
				row.Children(func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						ui.Row(c).Gap(8).Children(func() {
							ui.Text(c, lyricWorkbenchTimeText(line.At)).FontSize(10.5).FontFeatures("tnum").TextColor(p.muted)
							ui.Text(c, line.Text).FontSize(12).Grow(1)
						})
						if line.Translation != "" {
							ui.Text(c, line.Translation).FontSize(11).TextColor(p.muted)
						}
						if line.Transliteration != "" {
							ui.Text(c, line.Transliteration).FontSize(11).TextColor(p.muted)
						}
					})
				})
				if row.Clicked() {
					a.pl.Seek(line.At)
				}
			}
		})
	})
}
