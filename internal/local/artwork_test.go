package local

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"musme/internal/music"
)

// Same-name artwork wins over folder artwork, and a corrupt preferred file falls back.
func TestSameNameArtworkAndCorruptFallback(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "song.mp3"), mp3With(t, [2]string{"TIT2", "Song"}))
	write(t, filepath.Join(dir, "cover.jpg"), jpegData)
	write(t, filepath.Join(dir, "folder.png"), pngData)
	exact := write(t, filepath.Join(dir, "song.png"), pngData)

	s := scanned(t, dir)
	if got := songNamed(t, s, "Song").Album.ImageURL; got != music.FileURL(exact) {
		t.Fatalf("same-name artwork: %q", got)
	}
	if err := os.WriteFile(exact, []byte("broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cover.jpg"), []byte("broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	rescan(t, s)
	if got, want := songNamed(t, s, "Song").Album.ImageURL, music.FileURL(filepath.Join(dir, "folder.png")); got != want {
		t.Fatalf("corrupt artwork fallback: got %q want %q", got, want)
	}
}

// Unsupported or corrupt sidecars are not indexed as artwork.
func TestSidecarValidation(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "song.mp3"), mp3With(t, [2]string{"TIT2", "Song"}))
	write(t, filepath.Join(dir, "song.gif"), []byte("not a gif"))
	write(t, filepath.Join(dir, "cover.jpg"), []byte("not a jpeg"))
	write(t, filepath.Join(dir, "folder.png"), pngData[:len(pngData)/2])
	s := scanned(t, dir)
	if got := songNamed(t, s, "Song").Album.ImageURL; got != "" {
		t.Fatalf("invalid sidecar indexed: %q", got)
	}
}

// A missing cover records why it is missing, so the library check never
// blames extraction for a file that never had artwork.
func TestCoverProvenance(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "embedded.mp3"), mp3With(t, [2]string{"TIT2", "Embedded"}, [2]string{"APIC", string(pngData)}))
	write(t, filepath.Join(dir, "sidecar.mp3"), mp3With(t, [2]string{"TIT2", "Sidecar"}))
	write(t, filepath.Join(dir, "cover.jpg"), jpegData)
	write(t, filepath.Join(dir, "bare", "bare.mp3"), mp3With(t, [2]string{"TIT2", "Bare"}))

	s := scanned(t, dir)
	snapshot, err := s.VaultSnapshot(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	sources := map[string]string{}
	for _, track := range snapshot.Tracks {
		sources[track.Track.Name] = track.CoverSource
	}
	if got := sources["Embedded"]; got != "embedded" {
		t.Errorf("embedded artwork: %q", got)
	}
	if got := sources["Sidecar"]; got != "sidecar" {
		t.Errorf("sidecar artwork: %q", got)
	}
	if got := sources["Bare"]; got != "none" {
		t.Errorf("a file with no artwork: %q", got)
	}
}

// An older index with no cover provenance is re-read while keeping every stable track ID.
func TestCoverProvenanceBackfillsExistingIndex(t *testing.T) {
	dir, cache := t.TempDir(), t.TempDir()
	write(t, filepath.Join(dir, "bare", "bare.mp3"), mp3With(t, [2]string{"TIT2", "Bare"}))
	s := New(cache)
	s.AddFolders(dir)
	wait(t, s)
	before := songNamed(t, s, "Bare").ID
	indexPath := filepath.Join(cache, "index.json")
	b, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	var index indexFile
	if err := json.Unmarshal(b, &index); err != nil {
		t.Fatal(err)
	}
	if len(index.Tracks) != 1 || index.Tracks[0].CoverSource == "" || index.Tracks[0].Format == "" {
		t.Fatalf("unexpected fixture index: %+v", index)
	}
	for i := range index.Tracks {
		index.Tracks[i].CoverSource, index.Tracks[i].Format = "", ""
	}
	b, err = json.Marshal(index)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(indexPath, b, 0o600); err != nil {
		t.Fatal(err)
	}
	s = New(cache)
	s.AddFolders(dir)
	wait(t, s)
	if got := songNamed(t, s, "Bare").ID; got != before {
		t.Fatalf("backfill changed track ID: %q -> %q", before, got)
	}
	snapshot, err := s.VaultSnapshot(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Tracks) != 1 || snapshot.Tracks[0].CoverSource != "none" || snapshot.Tracks[0].Track.Album.Name != "" {
		t.Fatalf("provenance was not backfilled: %+v", snapshot.Tracks)
	}
}

// A corrupt embedded picture leaves a valid sidecar available.
func TestCorruptEmbeddedArtworkFallsBack(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "song.mp3"), mp3With(t, [2]string{"TIT2", "Song"}, [2]string{"APIC", string(pngData[:len(pngData)/2])}))
	side := write(t, filepath.Join(dir, "cover.png"), jpegData)
	s := scanned(t, dir)
	if got := songNamed(t, s, "Song").Album.ImageURL; got != music.FileURL(side) {
		t.Fatalf("embedded fallback: %q", got)
	}
}

// Identical embedded artwork is cached once even when it belongs to different files.
func TestEmbeddedArtworkExactDedupe(t *testing.T) {
	dir, cache := t.TempDir(), t.TempDir()
	for _, name := range []string{"one", "two"} {
		write(t, filepath.Join(dir, name+".mp3"), mp3With(t, [2]string{"TIT2", name}, [2]string{"APIC", string(pngData)}))
	}
	s := New(cache)
	s.AddFolders(dir)
	wait(t, s)
	files, err := os.ReadDir(filepath.Join(cache, "covers"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Fatalf("cached %d copies of identical artwork", len(files))
	}
}

// The perceptual hash survives re-encoding but separates reversed gradients without a tuned threshold.
func TestCoverPerceptualHash(t *testing.T) {
	gradient := func(reverse bool) image.Image {
		img := image.NewRGBA(image.Rect(0, 0, 32, 32))
		for y := range 32 {
			for x := range 32 {
				value := x
				if reverse {
					value = 31 - x
				}
				img.Set(x, y, color.RGBA{R: uint8(value * 8), G: uint8(value * 8), B: uint8(value * 8), A: 255})
			}
		}
		return img
	}
	original, err := inspectCover(encodedImage(t, "png", gradient(false)))
	if err != nil {
		t.Fatal(err)
	}
	reencoded, err := inspectCover(encodedImage(t, "jpeg", gradient(false)))
	if err != nil {
		t.Fatal(err)
	}
	if original.perceptual != reencoded.perceptual {
		t.Fatalf("re-encoding changed hash: %016x != %016x", original.perceptual, reencoded.perceptual)
	}
	reversed, err := inspectCover(encodedImage(t, "png", gradient(true)))
	if err != nil {
		t.Fatal(err)
	}
	if original.perceptual == reversed.perceptual {
		t.Fatal("opposite gradients share a perceptual hash")
	}
	if original.width != 32 || original.height != 32 {
		t.Fatalf("dimensions: %dx%d", original.width, original.height)
	}
}

func encodedImage(t *testing.T, format string, img image.Image) []byte {
	t.Helper()
	var out bytes.Buffer
	var err error
	if format == "jpeg" {
		err = jpeg.Encode(&out, img, nil)
	} else {
		err = png.Encode(&out, img)
	}
	if err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}
