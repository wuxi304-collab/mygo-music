package enrichment

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const galleryTestSource = "source-a"

// The same image content can belong to different artist IDs without mixing their pools.
func TestPoolKeepsArtistIdentitiesSeparate(t *testing.T) {
	pool := NewPool(nil)
	hash := strings.Repeat("a", 64)
	for _, artistID := range []string{"artist-a", "artist-b"} {
		image := galleryTestImage(artistID, "same-content", hash)
		if err := pool.Add(image); err != nil {
			t.Fatal(err)
		}
	}
	for _, artistID := range []string{"artist-a", "artist-b"} {
		images := pool.List(galleryTestSource, artistID)
		if len(images) != 1 || images[0].ArtistID != artistID {
			t.Fatalf("%s images=%+v", artistID, images)
		}
		if _, ok := pool.Get(galleryTestSource, "artist-c", images[0].ID); ok {
			t.Fatal("image was visible under an unrelated artist ID")
		}
	}
	if pool.List(galleryTestSource, "") != nil {
		t.Fatal("empty artist ID exposed images")
	}
}

// Identical artist IDs, image IDs, and content remain separate across sources.
func TestPoolScopesIdentityAndContentToSource(t *testing.T) {
	pool := NewPool(nil)
	first := galleryTestImage("artist-a", "shared-image", strings.Repeat("a", 64))
	second := first
	second.Source = "source-b"
	if err := pool.Add(first); err != nil {
		t.Fatal(err)
	}
	if err := pool.Add(second); err != nil {
		t.Fatal(err)
	}
	second.Kind = GalleryBanner
	if err := pool.Put(second); err != nil {
		t.Fatal(err)
	}
	for _, image := range []GalleryImage{first, second} {
		images := pool.List(image.Source, image.ArtistID)
		if len(images) != 1 || !reflect.DeepEqual(images[0], image) {
			t.Fatalf("%s images=%+v", image.Source, images)
		}
	}
	if _, ok := pool.Get(second.Source, first.ArtistID, first.ID); !ok {
		t.Fatal("source-specific image was not found")
	}
	if _, ok := pool.Get("source-c", first.ArtistID, first.ID); ok {
		t.Fatal("image was visible under an unrelated source")
	}
	if err := pool.SetFavorite("source-c", first.ArtistID, first.ID, true); !errors.Is(err, ErrGalleryImageNotFound) {
		t.Fatalf("cross-source favorite err=%v", err)
	}
	if err := pool.VerifyLocal(t.TempDir(), "source-c", first.ArtistID, first.ID); !errors.Is(err, ErrGalleryImageNotFound) {
		t.Fatalf("cross-source verification err=%v", err)
	}
	if err := pool.Remove("source-c", first.ArtistID, first.ID); !errors.Is(err, ErrGalleryImageNotFound) {
		t.Fatalf("cross-source removal err=%v", err)
	}
	if err := pool.SetFavorite(second.Source, second.ArtistID, second.ID, true); err != nil {
		t.Fatal(err)
	}
	got, _ := pool.Get(first.Source, first.ArtistID, first.ID)
	if got.Favorite {
		t.Fatal("cross-source favorite changed the original image")
	}
	if err := pool.Remove(second.Source, second.ArtistID, second.ID); err != nil {
		t.Fatal(err)
	}
	if got := pool.List(first.Source, first.ArtistID); len(got) != 1 {
		t.Fatalf("cross-source removal changed original images=%+v", got)
	}
}

// Adding the same artist/content hash twice keeps the first stable record only.
func TestPoolDeduplicatesArtistContentHash(t *testing.T) {
	pool := NewPool(nil)
	first := galleryTestImage("artist-a", "stable-one", strings.Repeat("a", 64))
	if err := pool.Add(first); err != nil {
		t.Fatal(err)
	}
	duplicate := first
	duplicate.ID = "stable-two"
	duplicate.URL = "https://example.com/another-copy.jpg"
	duplicate.Favorite = true
	duplicate.RecencyAt = first.RecencyAt.Add(time.Hour)
	if err := pool.Add(duplicate); err != nil {
		t.Fatal(err)
	}
	images := pool.List(first.Source, first.ArtistID)
	if len(images) != 1 || !reflect.DeepEqual(images[0], first) {
		t.Fatalf("deduplicated images=%+v want=%+v", images, first)
	}
	conflict := first
	conflict.ContentSHA256 = strings.Repeat("b", 64)
	if err := pool.Add(conflict); !errors.Is(err, ErrDuplicateGalleryImage) {
		t.Fatalf("conflicting ID err=%v", err)
	}
}

// Gallery ordering is favorite, recency, then stable ID regardless of insertion order.
func TestPoolOrdersGalleryDeterministically(t *testing.T) {
	pool := NewPool(nil)
	base := time.Unix(1000, 0).UTC()
	images := []GalleryImage{
		galleryTestImage("artist-a", "recent", strings.Repeat("1", 64)),
		galleryTestImage("artist-a", "tie-b", strings.Repeat("2", 64)),
		galleryTestImage("artist-a", "favorite-old", strings.Repeat("3", 64)),
		galleryTestImage("artist-a", "tie-a", strings.Repeat("4", 64)),
	}
	images[0].RecencyAt = base.Add(3 * time.Hour)
	images[1].RecencyAt = base.Add(2 * time.Hour)
	images[2].RecencyAt = base
	images[2].Favorite = true
	images[3].RecencyAt = base.Add(2 * time.Hour)
	for _, image := range images {
		if err := pool.Add(image); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{"favorite-old", "recent", "tie-a", "tie-b"}
	if got := galleryImageIDs(pool.List(galleryTestSource, "artist-a")); !reflect.DeepEqual(got, want) {
		t.Fatalf("order=%v want=%v", got, want)
	}
	if err := pool.SetFavorite(galleryTestSource, "artist-a", "tie-b", true); err != nil {
		t.Fatal(err)
	}
	want = []string{"tie-b", "favorite-old", "recent", "tie-a"}
	if got := galleryImageIDs(pool.List(galleryTestSource, "artist-a")); !reflect.DeepEqual(got, want) {
		t.Fatalf("favorite order=%v want=%v", got, want)
	}
	listed := pool.List(galleryTestSource, "artist-a")
	listed[0].ID = "mutated"
	if got, _ := pool.Get(galleryTestSource, "artist-a", "tie-b"); got.ID != "tie-b" {
		t.Fatal("mutating List result changed the pool")
	}
}

// Invalid identity, provenance, URLs, dimensions, hashes, and generated images are rejected.
func TestPoolRejectsInvalidGalleryImages(t *testing.T) {
	valid := galleryTestImage("artist-a", "image-a", strings.Repeat("a", 64))
	tests := []struct {
		name   string
		change func(*GalleryImage)
	}{
		{name: "missing source", change: func(image *GalleryImage) { image.Source = "" }},
		{name: "padded source", change: func(image *GalleryImage) { image.Source = " source-a" }},
		{name: "missing artist", change: func(image *GalleryImage) { image.ArtistID = "" }},
		{name: "padded artist", change: func(image *GalleryImage) { image.ArtistID = " artist-a" }},
		{name: "unknown kind", change: func(image *GalleryImage) { image.Kind = "random" }},
		{name: "AI generated", change: func(image *GalleryImage) { image.AIGenerated = true }},
		{name: "missing provider", change: func(image *GalleryImage) { image.Provider = "" }},
		{name: "missing license", change: func(image *GalleryImage) { image.License = "" }},
		{name: "missing source page", change: func(image *GalleryImage) { image.SourcePage = "" }},
		{name: "missing provenance", change: func(image *GalleryImage) { image.Provenance = Provenance{} }},
		{name: "missing provenance provider", change: func(image *GalleryImage) { image.Provenance.Provider = "" }},
		{name: "missing provenance source", change: func(image *GalleryImage) { image.Provenance.SourceURL = "" }},
		{name: "zero width", change: func(image *GalleryImage) { image.Width = 0 }},
		{name: "negative height", change: func(image *GalleryImage) { image.Height = -1 }},
		{name: "FTP image", change: func(image *GalleryImage) { image.URL = "ftp://example.com/image.jpg" }},
		{name: "insecure image", change: func(image *GalleryImage) { image.URL = "http://example.com/image.jpg" }},
		{name: "relative image", change: func(image *GalleryImage) { image.URL = "/image.jpg" }},
		{name: "userinfo image", change: func(image *GalleryImage) { image.URL = "https://user:pass@example.com/image.jpg" }},
		{name: "userinfo thumbnail", change: func(image *GalleryImage) { image.ThumbnailURL = "https://user@example.com/thumb.jpg" }},
		{name: "userinfo source", change: func(image *GalleryImage) { image.SourcePage = "https://user@example.com/source" }},
		{name: "userinfo provenance", change: func(image *GalleryImage) { image.Provenance.SourceURL = "https://user@example.com/source" }},
		{name: "short hash", change: func(image *GalleryImage) { image.ContentSHA256 = "abc" }},
		{name: "nonhex hash", change: func(image *GalleryImage) { image.ContentSHA256 = strings.Repeat("z", 64) }},
		{name: "absolute local path", change: func(image *GalleryImage) { image.LocalPath = "/cache/image.jpg" }},
		{name: "traversal local path", change: func(image *GalleryImage) { image.LocalPath = "../image.jpg" }},
		{name: "unclean local path", change: func(image *GalleryImage) { image.LocalPath = "images/../image.jpg" }},
		{name: "drive local path", change: func(image *GalleryImage) { image.LocalPath = `C:\cache\image.jpg` }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			image := valid
			test.change(&image)
			if err := NewPool(nil).Add(image); !errors.Is(err, ErrInvalidGalleryImage) {
				t.Fatalf("err=%v", err)
			}
		})
	}
	valid.ID = ""
	if err := NewPool(nil).Put(valid); !errors.Is(err, ErrInvalidGalleryImage) {
		t.Fatalf("Put without stable ID err=%v", err)
	}
}

// Put updates an explicit image ID while preserving its added timestamp and hash uniqueness.
func TestPoolPutUpdatesWithoutChangingIdentity(t *testing.T) {
	pool := NewPool(nil)
	image := galleryTestImage("artist-a", "image-a", strings.Repeat("a", 64))
	image.ContentSHA256 = strings.ToUpper(image.ContentSHA256)
	if err := pool.Put(image); err != nil {
		t.Fatal(err)
	}
	updated := image
	updated.Kind = GalleryBanner
	updated.URL = "https://example.com/banner.jpg"
	updated.RecencyAt = image.RecencyAt.Add(time.Hour)
	updated.AddedAt = time.Time{}
	if err := pool.Put(updated); err != nil {
		t.Fatal(err)
	}
	got, ok := pool.Get(image.Source, image.ArtistID, image.ID)
	if !ok || got.Kind != GalleryBanner || got.URL != updated.URL || !got.AddedAt.Equal(image.AddedAt) || got.ContentSHA256 != strings.ToLower(image.ContentSHA256) {
		t.Fatalf("updated=%+v ok=%v", got, ok)
	}
	duplicate := galleryTestImage(image.ArtistID, "image-b", image.ContentSHA256)
	if err := pool.Put(duplicate); !errors.Is(err, ErrDuplicateGalleryImage) {
		t.Fatalf("duplicate Put err=%v", err)
	}
}

// Favorites persist and can be cleared without altering image recency.
func TestPoolSetFavoritePersists(t *testing.T) {
	var saved []byte
	pool := NewPool(func(data []byte) error {
		saved = append([]byte(nil), data...)
		return nil
	})
	image := galleryTestImage("artist-a", "image-a", strings.Repeat("a", 64))
	if err := pool.Add(image); err != nil {
		t.Fatal(err)
	}
	if err := pool.SetFavorite(image.Source, image.ArtistID, image.ID, true); err != nil {
		t.Fatal(err)
	}
	got, _ := pool.Get(image.Source, image.ArtistID, image.ID)
	if !got.Favorite || !got.RecencyAt.Equal(image.RecencyAt) || len(saved) == 0 {
		t.Fatalf("favorite=%+v saved=%d", got, len(saved))
	}
	if err := pool.SetFavorite(image.Source, image.ArtistID, image.ID, false); err != nil {
		t.Fatal(err)
	}
	got, _ = pool.Get(image.Source, image.ArtistID, image.ID)
	if got.Favorite {
		t.Fatal("favorite was not cleared")
	}
	if err := pool.SetFavorite(image.Source, image.ArtistID, "missing", true); !errors.Is(err, ErrGalleryImageNotFound) {
		t.Fatalf("missing favorite err=%v", err)
	}
}

// Local verification accepts matching bytes and rejects changed or missing cached files.
func TestPoolVerifyLocalGalleryHash(t *testing.T) {
	cacheDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(cacheDir, "images"), 0o700); err != nil {
		t.Fatal(err)
	}
	content := []byte("original image bytes")
	localPath := filepath.Join("images", "portrait.jpg")
	if err := os.WriteFile(filepath.Join(cacheDir, filepath.FromSlash(localPath)), content, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(content)
	image := galleryTestImage("artist-a", "image-a", hex.EncodeToString(sum[:]))
	image.LocalPath = localPath
	pool := NewPool(nil)
	if err := pool.Add(image); err != nil {
		t.Fatal(err)
	}
	if err := pool.VerifyLocal(cacheDir, image.Source, image.ArtistID, image.ID); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cacheDir, filepath.FromSlash(localPath)), []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := pool.VerifyLocal(cacheDir, image.Source, image.ArtistID, image.ID); !errors.Is(err, ErrGalleryHashMismatch) {
		t.Fatalf("mismatch err=%v", err)
	}
	if err := os.Remove(filepath.Join(cacheDir, filepath.FromSlash(localPath))); err != nil {
		t.Fatal(err)
	}
	if err := pool.VerifyLocal(cacheDir, image.Source, image.ArtistID, image.ID); err == nil {
		t.Fatal("missing local file verified")
	}
	image.LocalPath = ""
	if err := pool.Put(image); err != nil {
		t.Fatal(err)
	}
	if err := pool.VerifyLocal(cacheDir, image.Source, image.ArtistID, image.ID); !errors.Is(err, ErrGalleryLocalPath) {
		t.Fatalf("no local path err=%v", err)
	}
}

// File-backed pools reload metadata, favorites, ordering, and removals from app-cache JSON.
func TestPoolFilePersistenceReloads(t *testing.T) {
	cacheDir := t.TempDir()
	poolPath := filepath.Join(cacheDir, "artist-gallery.json")
	pool, err := NewFilePool(poolPath)
	if err != nil {
		t.Fatal(err)
	}
	first := galleryTestImage("artist-a", "image-a", strings.Repeat("a", 64))
	second := galleryTestImage("artist-a", "image-b", strings.Repeat("b", 64))
	second.RecencyAt = first.RecencyAt.Add(time.Hour)
	for _, image := range []GalleryImage{first, second} {
		if err := pool.Add(image); err != nil {
			t.Fatal(err)
		}
	}
	otherSource := first
	otherSource.Source = "source-b"
	if err := pool.Add(otherSource); err != nil {
		t.Fatal(err)
	}
	if err := pool.SetFavorite(first.Source, first.ArtistID, first.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := pool.Remove(second.Source, second.ArtistID, second.ID); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewFilePool(poolPath)
	if err != nil {
		t.Fatal(err)
	}
	want := pool.List(first.Source, first.ArtistID)
	if got := reloaded.List(first.Source, first.ArtistID); !reflect.DeepEqual(got, want) || len(got) != 1 || !got[0].Favorite {
		t.Fatalf("reloaded=%+v want=%+v", got, want)
	}
	if _, ok := reloaded.Get(second.Source, second.ArtistID, second.ID); ok {
		t.Fatal("removed image returned after reload")
	}
	if got := reloaded.List(otherSource.Source, otherSource.ArtistID); len(got) != 1 || !reflect.DeepEqual(got[0], otherSource) {
		t.Fatalf("other source reloaded=%+v", got)
	}
}

// A failed atomic write rolls back additions, replacements, favorites, and removals.
func TestPoolPersistenceFailureRollsBack(t *testing.T) {
	writeErr := errors.New("disk full")
	fail := false
	writes := 0
	pool := NewPool(func([]byte) error {
		writes++
		if fail {
			return writeErr
		}
		return nil
	})
	image := galleryTestImage("artist-a", "image-a", strings.Repeat("a", 64))
	if err := pool.Add(image); err != nil {
		t.Fatal(err)
	}
	fail = true
	updated := image
	updated.ContentSHA256 = strings.Repeat("b", 64)
	updated.RecencyAt = image.RecencyAt.Add(time.Hour)
	if err := pool.Put(updated); !errors.Is(err, writeErr) {
		t.Fatalf("Put err=%v", err)
	}
	if got, _ := pool.Get(image.Source, image.ArtistID, image.ID); !reflect.DeepEqual(got, image) {
		t.Fatalf("failed Put changed record: %+v", got)
	}
	if err := pool.SetFavorite(image.Source, image.ArtistID, image.ID, true); !errors.Is(err, writeErr) {
		t.Fatalf("favorite err=%v", err)
	}
	if err := pool.Remove(image.Source, image.ArtistID, image.ID); !errors.Is(err, writeErr) {
		t.Fatalf("remove err=%v", err)
	}
	other := galleryTestImage("artist-a", "image-b", strings.Repeat("c", 64))
	if err := pool.Add(other); !errors.Is(err, writeErr) {
		t.Fatalf("add err=%v", err)
	}
	if got := pool.List(image.Source, image.ArtistID); len(got) != 1 || !reflect.DeepEqual(got[0], image) {
		t.Fatalf("failed writes changed pool: %+v", got)
	}
	if writes != 5 {
		t.Fatalf("writer calls=%d", writes)
	}
}

// Pool loading rejects missing sources and collisions within one source.
func TestPoolLoadValidatesSourceScopedIdentity(t *testing.T) {
	first := galleryTestImage("artist-a", "image-a", strings.Repeat("a", 64))
	second := first
	second.Source = "source-b"
	missingSource := first
	missingSource.Source = ""
	tests := []struct {
		name   string
		images []GalleryImage
		kind   error
	}{
		{name: "separate sources", images: []GalleryImage{first, second}},
		{name: "missing source", images: []GalleryImage{missingSource}, kind: ErrInvalidGalleryImage},
		{name: "duplicate content", images: []GalleryImage{first, first}, kind: ErrDuplicateGalleryImage},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			raw, err := json.Marshal(galleryPoolFile{Version: 1, Images: test.images})
			if err != nil {
				t.Fatal(err)
			}
			err = NewPool(nil).load(raw)
			if test.kind == nil && err != nil || test.kind != nil && !errors.Is(err, test.kind) {
				t.Fatalf("load err=%v want=%v", err, test.kind)
			}
		})
	}
}

// Generated IDs are stable for the same artist and content without relying on names.
func TestPoolGeneratedGalleryIDsAreStable(t *testing.T) {
	image := galleryTestImage("artist-a", "ignored", strings.Repeat("a", 64))
	image.ID = ""
	first := NewPool(nil)
	second := NewPool(nil)
	if err := first.Add(image); err != nil {
		t.Fatal(err)
	}
	if err := second.Add(image); err != nil {
		t.Fatal(err)
	}
	one := first.List(image.Source, image.ArtistID)[0]
	two := second.List(image.Source, image.ArtistID)[0]
	if one.ID == "" || one.ID != two.ID {
		t.Fatalf("IDs=%q and %q", one.ID, two.ID)
	}
	otherSource := image
	otherSource.Source = "source-b"
	if err := first.Add(otherSource); err != nil {
		t.Fatal(err)
	}
	other := first.List(otherSource.Source, otherSource.ArtistID)[0]
	if other.ID == one.ID {
		t.Fatal("generated image ID collided across sources")
	}
	if err := first.Add(image); err != nil {
		t.Fatal(err)
	}
	if got := first.List(image.Source, image.ArtistID); len(got) != 1 {
		t.Fatalf("repeated Add produced %d images", len(got))
	}
}

func galleryTestImage(artistID, imageID, contentHash string) GalleryImage {
	source := fmt.Sprintf("https://example.com/artists/%s/images/%s", artistID, imageID)
	stamp := time.Unix(1000, 0).UTC()
	return GalleryImage{
		ID:            imageID,
		Source:        galleryTestSource,
		ArtistID:      artistID,
		Kind:          GalleryAvatar,
		URL:           source + ".jpg",
		ThumbnailURL:  source + "-thumb.jpg",
		Creator:       "Photographer",
		License:       "CC BY-SA 4.0",
		SourcePage:    source,
		Provider:      "Example",
		ContentSHA256: contentHash,
		Width:         1200,
		Height:        800,
		AddedAt:       stamp,
		RecencyAt:     stamp,
		Provenance: Provenance{
			Provider: "Example", SourceURL: source, RetrievedAt: stamp, Native: true,
		},
	}
}

func galleryImageIDs(images []GalleryImage) []string {
	ids := make([]string, len(images))
	for i, image := range images {
		ids[i] = image.ID
	}
	return ids
}
