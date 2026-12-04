package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/text/width"
)

// artistProfile is what the data side knows about an artist, from its file.
// Empty fields are unknown; an ambiguous name is not a profile to show.
type artistProfile struct {
	Name      string `json:"name"`
	Ambiguous bool   `json:"ambiguous"`
	Biography string `json:"biography"`
	Born      string `json:"born"`
	Country   string `json:"country"`
	SourceURL string `json:"sourceUrl"`
	FetchedAt string `json:"fetchedAt"`
}

type artistProfileFile struct {
	Version  int             `json:"version"`
	Profiles []artistProfile `json:"profiles"`
}

type artistProfileCache struct {
	loaded  bool
	mod     time.Time
	checked time.Time
	byName  map[string]artistProfile
}

// artistProfilesFile is where the data side writes what it found.
func artistProfilesFile() string {
	return filepath.Join(userDataDir(""), "artist-profiles.json")
}

// profileFor returns the profile of the artist with this name, if the data
// side found one that is not ambiguous. The file is reread when it changes,
// at most every few seconds, so a profile written while the app runs shows.
func (a *app) profileFor(name string) (artistProfile, bool) {
	a.loadArtistProfiles()
	p, ok := a.profiles.byName[artistProfileKey(name)]
	if !ok || p.Ambiguous {
		return p, false
	}
	return p, true
}

// artistSuggestionDetail is the one line under an artist in the search
// field's drop-down: what they are known for, if the data side knows.
func artistSuggestionDetail(a *app, name string) string {
	p, ok := a.profileFor(name)
	if !ok {
		return ""
	}
	if bio := strings.TrimSpace(p.Biography); bio != "" {
		return bio
	}
	var bits []string
	if p.Country != "" {
		bits = append(bits, p.Country)
	}
	if p.Born != "" {
		bits = append(bits, p.Born)
	}
	return strings.Join(bits, " · ")
}

func (a *app) loadArtistProfiles() {
	cache := &a.profiles
	if cache.loaded && !cache.checked.IsZero() && time.Since(cache.checked) < 5*time.Second {
		return
	}
	cache.checked = time.Now()
	path := artistProfilesFile()
	info, err := os.Stat(path)
	if err != nil {
		cache.loaded = true
		return
	}
	if cache.loaded && info.ModTime().Equal(cache.mod) {
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var file artistProfileFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return
	}
	byName := make(map[string]artistProfile, len(file.Profiles))
	for _, p := range file.Profiles {
		key := artistProfileKey(p.Name)
		if key != "" {
			byName[key] = p
		}
	}
	cache.loaded, cache.mod, cache.byName = true, info.ModTime(), byName
}

// artistProfileKey is the same name key the data-side writer uses to merge
// profiles: width-folded, whitespace-collapsed and case-folded. It only finds
// a saved profile; the artist's display name is never rewritten.
func artistProfileKey(name string) string {
	name = width.Fold.String(name)
	name = strings.ReplaceAll(name, "\u2019", "'")
	name = strings.ReplaceAll(name, "\u2018", "'")
	name = strings.ReplaceAll(name, "\u201c", `"`)
	name = strings.ReplaceAll(name, "\u201d", `"`)
	name = strings.ToLower(strings.TrimSpace(name))
	return strings.Join(strings.Fields(name), " ")
}
