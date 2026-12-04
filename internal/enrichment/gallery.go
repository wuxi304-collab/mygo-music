package enrichment

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// GalleryImageKind describes how an artist image is used, not what it depicts.
type GalleryImageKind string

const (
	GalleryAvatar GalleryImageKind = "avatar"
	GalleryBanner GalleryImageKind = "banner"
	GalleryStage  GalleryImageKind = "stage"
	GalleryOther  GalleryImageKind = "other"
)

// GalleryImage is one sourced image belonging to an exact artist ID.
// LocalPath is relative to the app cache; the pool never downloads image bytes.
type GalleryImage struct {
	ID            string           `json:"id"`
	Source        string           `json:"source"`
	ArtistID      string           `json:"artistId"`
	Kind          GalleryImageKind `json:"kind"`
	URL           string           `json:"url"`
	ThumbnailURL  string           `json:"thumbnailUrl,omitempty"`
	LocalPath     string           `json:"localPath,omitempty"`
	Creator       string           `json:"creator,omitempty"`
	License       string           `json:"license,omitempty"`
	SourcePage    string           `json:"sourcePage"`
	Provider      string           `json:"provider"`
	ContentSHA256 string           `json:"contentSha256"`
	Width         int              `json:"width"`
	Height        int              `json:"height"`
	Favorite      bool             `json:"favorite"`
	AddedAt       time.Time        `json:"addedAt"`
	RecencyAt     time.Time        `json:"recencyAt"`
	Provenance    Provenance       `json:"provenance"`
	AIGenerated   bool             `json:"aiGenerated"`
}

var (
	ErrInvalidGalleryImage   = errors.New("enrichment: invalid gallery image")
	ErrGalleryImageNotFound  = errors.New("enrichment: gallery image not found")
	ErrDuplicateGalleryImage = errors.New("enrichment: duplicate gallery image")
	ErrGalleryHashMismatch   = errors.New("enrichment: gallery image hash mismatch")
	ErrGalleryLocalPath      = errors.New("enrichment: invalid gallery cache path")
)

// PoolWriter atomically replaces the complete JSON pool. A nil writer keeps
// the pool in memory. The caller is responsible for supplying an atomic writer.
type PoolWriter func([]byte) error

type galleryKey struct {
	source   string
	artistID string
	imageID  string
}

type galleryPoolFile struct {
	Version int            `json:"version"`
	Images  []GalleryImage `json:"images"`
}

// Pool stores images by source and artist ID. It performs no discovery:
// importers must establish that a sourced image depicts that artist and flag
// generated images.
type Pool struct {
	mu     sync.RWMutex
	save   PoolWriter
	images map[galleryKey]GalleryImage
}

// NewPool creates an empty in-memory pool with optional JSON persistence.
func NewPool(save PoolWriter) *Pool {
	return &Pool{save: save, images: make(map[galleryKey]GalleryImage)}
}

// NewFilePool loads a pool from path, or creates an empty pool if it is absent.
// path must be inside the app cache, never in the music library or app config.
func NewFilePool(cachePath string) (*Pool, error) {
	if strings.TrimSpace(cachePath) == "" {
		return nil, fmt.Errorf("%w: empty pool path", ErrInvalidGalleryImage)
	}
	pool := NewPool(func(data []byte) error {
		if err := os.MkdirAll(filepath.Dir(cachePath), 0o700); err != nil {
			return err
		}
		return writeCacheAtomic(cachePath, data)
	})
	raw, err := os.ReadFile(cachePath)
	if errors.Is(err, os.ErrNotExist) {
		return pool, nil
	}
	if err != nil {
		return nil, fmt.Errorf("enrichment: read gallery pool: %w", err)
	}
	if err := pool.load(raw); err != nil {
		return nil, err
	}
	return pool, nil
}

// Add inserts a new image. A missing ID is derived deterministically from the
// source, artist ID, and content hash. An existing source/artist/hash tuple is
// left unchanged.
func (p *Pool) Add(image GalleryImage) error {
	if err := validateGalleryImage(image, false); err != nil {
		return err
	}
	image.ContentSHA256 = strings.ToLower(image.ContentSHA256)
	if image.ID == "" {
		image.ID = galleryImageID(image.Source, image.ArtistID, image.ContentSHA256)
	}
	prepared := prepareGalleryImage(image, nil)
	key := galleryKey{source: prepared.Source, artistID: prepared.ArtistID, imageID: prepared.ID}

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.hasContentHashLocked(prepared.Source, prepared.ArtistID, prepared.ContentSHA256) {
		return nil
	}
	if _, exists := p.images[key]; exists {
		return fmt.Errorf("%w: image ID already has different content", ErrDuplicateGalleryImage)
	}
	p.images[key] = prepared
	if err := p.saveLocked(); err != nil {
		delete(p.images, key)
		return err
	}
	return nil
}

// Put inserts or replaces an image with an explicit stable ID. Replacing an
// image preserves its original AddedAt and cannot duplicate another hash.
func (p *Pool) Put(image GalleryImage) error {
	if err := validateGalleryImage(image, true); err != nil {
		return err
	}
	image.ContentSHA256 = strings.ToLower(image.ContentSHA256)
	key := galleryKey{source: image.Source, artistID: image.ArtistID, imageID: image.ID}

	p.mu.Lock()
	defer p.mu.Unlock()
	previous, existed := p.images[key]
	var old *GalleryImage
	if existed {
		old = &previous
	}
	prepared := prepareGalleryImage(image, old)
	for otherKey, other := range p.images {
		if otherKey != key && other.Source == prepared.Source && other.ArtistID == prepared.ArtistID && other.ContentSHA256 == prepared.ContentSHA256 {
			return fmt.Errorf("%w: content already belongs to image %q", ErrDuplicateGalleryImage, other.ID)
		}
	}
	p.images[key] = prepared
	if err := p.saveLocked(); err != nil {
		if existed {
			p.images[key] = previous
		} else {
			delete(p.images, key)
		}
		return err
	}
	return nil
}

// List returns a detached, deterministically ordered slice for one source and
// artist: favorites first, then newest RecencyAt, then stable image ID.
func (p *Pool) List(source, artistID string) []GalleryImage {
	p.mu.RLock()
	defer p.mu.RUnlock()
	var images []GalleryImage
	for _, image := range p.images {
		if image.Source == source && image.ArtistID == artistID {
			images = append(images, image)
		}
	}
	sort.Slice(images, func(i, j int) bool { return galleryImageLess(images[i], images[j]) })
	return images
}

// Get returns a detached image record for an exact source/artist/image ID tuple.
func (p *Pool) Get(source, artistID, imageID string) (GalleryImage, bool) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	image, ok := p.images[galleryKey{source: source, artistID: artistID, imageID: imageID}]
	return image, ok
}

// SetFavorite changes a favorite without treating that action as new recency.
func (p *Pool) SetFavorite(source, artistID, imageID string, favorite bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	key := galleryKey{source: source, artistID: artistID, imageID: imageID}
	image, ok := p.images[key]
	if !ok {
		return ErrGalleryImageNotFound
	}
	previous := image.Favorite
	image.Favorite = favorite
	p.images[key] = image
	if err := p.saveLocked(); err != nil {
		image.Favorite = previous
		p.images[key] = image
		return err
	}
	return nil
}

// VerifyLocal hashes a cached image beneath cacheDir and compares it with the
// record. Absolute paths, traversal, symlinks outside the cache, and mismatches
// are rejected. No local path is an error rather than a successful verification.
func (p *Pool) VerifyLocal(cacheDir, source, artistID, imageID string) error {
	image, ok := p.Get(source, artistID, imageID)
	if !ok {
		return ErrGalleryImageNotFound
	}
	if image.LocalPath == "" {
		return fmt.Errorf("%w: image has no local file", ErrGalleryLocalPath)
	}
	localPath, err := galleryLocalPath(cacheDir, image.LocalPath)
	if err != nil {
		return err
	}
	file, err := os.Open(localPath)
	if err != nil {
		return fmt.Errorf("enrichment: open cached gallery image: %w", err)
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return fmt.Errorf("enrichment: hash cached gallery image: %w", err)
	}
	if hex.EncodeToString(hash.Sum(nil)) != image.ContentSHA256 {
		return fmt.Errorf("%w: %s/%s", ErrGalleryHashMismatch, artistID, imageID)
	}
	return nil
}

// Remove deletes an image record but leaves any cached bytes to app-cache GC.
func (p *Pool) Remove(source, artistID, imageID string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	key := galleryKey{source: source, artistID: artistID, imageID: imageID}
	previous, ok := p.images[key]
	if !ok {
		return ErrGalleryImageNotFound
	}
	delete(p.images, key)
	if err := p.saveLocked(); err != nil {
		p.images[key] = previous
		return err
	}
	return nil
}

func (p *Pool) hasContentHashLocked(source, artistID, contentHash string) bool {
	for _, image := range p.images {
		if image.Source == source && image.ArtistID == artistID && image.ContentSHA256 == contentHash {
			return true
		}
	}
	return false
}

func (p *Pool) saveLocked() error {
	if p.save == nil {
		return nil
	}
	file := galleryPoolFile{Version: 1, Images: make([]GalleryImage, 0, len(p.images))}
	for _, image := range p.images {
		file.Images = append(file.Images, image)
	}
	sort.Slice(file.Images, func(i, j int) bool {
		if file.Images[i].Source != file.Images[j].Source {
			return file.Images[i].Source < file.Images[j].Source
		}
		if file.Images[i].ArtistID != file.Images[j].ArtistID {
			return file.Images[i].ArtistID < file.Images[j].ArtistID
		}
		return file.Images[i].ID < file.Images[j].ID
	})
	raw, err := json.Marshal(file)
	if err != nil {
		return fmt.Errorf("enrichment: encode gallery pool: %w", err)
	}
	raw = append(raw, '\n')
	if err := p.save(raw); err != nil {
		return fmt.Errorf("enrichment: save gallery pool: %w", err)
	}
	return nil
}

func (p *Pool) load(raw []byte) error {
	var file galleryPoolFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return fmt.Errorf("enrichment: decode gallery pool: %w", err)
	}
	if file.Version != 1 {
		return fmt.Errorf("enrichment: unsupported gallery pool version %d", file.Version)
	}
	images := make(map[galleryKey]GalleryImage, len(file.Images))
	for _, image := range file.Images {
		if err := validateGalleryImage(image, true); err != nil {
			return err
		}
		if image.AddedAt.IsZero() || image.RecencyAt.IsZero() {
			return fmt.Errorf("%w: missing timestamps", ErrInvalidGalleryImage)
		}
		image.ContentSHA256 = strings.ToLower(image.ContentSHA256)
		key := galleryKey{source: image.Source, artistID: image.ArtistID, imageID: image.ID}
		if _, exists := images[key]; exists {
			return fmt.Errorf("%w: duplicate image ID", ErrDuplicateGalleryImage)
		}
		for _, other := range images {
			if other.Source == image.Source && other.ArtistID == image.ArtistID && other.ContentSHA256 == image.ContentSHA256 {
				return fmt.Errorf("%w: duplicate artist/content hash", ErrDuplicateGalleryImage)
			}
		}
		images[key] = image
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.images = images
	return nil
}

func prepareGalleryImage(image GalleryImage, previous *GalleryImage) GalleryImage {
	now := time.Now().UTC()
	if previous != nil {
		image.AddedAt = previous.AddedAt
	}
	if image.AddedAt.IsZero() {
		image.AddedAt = now
	}
	if image.RecencyAt.IsZero() {
		image.RecencyAt = image.AddedAt
	}
	return image
}

func validateGalleryImage(image GalleryImage, requireID bool) error {
	invalid := func(format string, args ...any) error {
		return fmt.Errorf("%w: %s", ErrInvalidGalleryImage, fmt.Sprintf(format, args...))
	}
	if image.Source == "" || image.Source != strings.TrimSpace(image.Source) {
		return invalid("source is required")
	}
	if strings.TrimSpace(image.ArtistID) == "" || image.ArtistID != strings.TrimSpace(image.ArtistID) {
		return invalid("artist ID is required")
	}
	if requireID || image.ID != "" {
		if strings.TrimSpace(image.ID) == "" || image.ID != strings.TrimSpace(image.ID) {
			return invalid("image ID is required")
		}
	}
	switch image.Kind {
	case GalleryAvatar, GalleryBanner, GalleryStage, GalleryOther:
	default:
		return invalid("unknown image kind %q", image.Kind)
	}
	if image.AIGenerated {
		return invalid("AI-generated images are not allowed")
	}
	if err := validateGalleryURL(image.URL, true); err != nil {
		return invalid("image URL: %v", err)
	}
	if err := validateGalleryURL(image.ThumbnailURL, false); err != nil {
		return invalid("thumbnail URL: %v", err)
	}
	if err := validateGalleryURL(image.SourcePage, true); err != nil {
		return invalid("source page: %v", err)
	}
	if strings.TrimSpace(image.Provider) == "" {
		return invalid("provider is required")
	}
	if strings.TrimSpace(image.License) == "" {
		return invalid("license is required")
	}
	if strings.TrimSpace(image.Provenance.Provider) == "" {
		return invalid("provenance provider is required")
	}
	if err := validateGalleryURL(image.Provenance.SourceURL, true); err != nil {
		return invalid("provenance source: %v", err)
	}
	if image.Width <= 0 || image.Height <= 0 {
		return invalid("dimensions must be positive")
	}
	decoded, err := hex.DecodeString(image.ContentSHA256)
	if err != nil || len(decoded) != sha256.Size {
		return invalid("content SHA-256 is required")
	}
	if err := validateGalleryLocalPath(image.LocalPath); err != nil {
		return invalid("local path: %v", err)
	}
	return nil
}

func validateGalleryURL(raw string, required bool) error {
	if raw == "" && !required {
		return nil
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return errors.New("invalid URL")
	}
	if !strings.EqualFold(parsed.Scheme, "https") || parsed.Hostname() == "" || parsed.User != nil {
		return errors.New("URL must be HTTPS without userinfo")
	}
	return nil
}

func validateGalleryLocalPath(local string) error {
	if local == "" {
		return nil
	}
	portable := strings.ReplaceAll(local, "\\", "/")
	if strings.Contains(portable, ":") || path.IsAbs(portable) || filepath.IsAbs(local) || filepath.VolumeName(local) != "" || path.Clean(portable) != portable || portable == "." || portable == ".." || strings.HasPrefix(portable, "../") {
		return errors.New("path must be a clean relative cache path")
	}
	return nil
}

func galleryLocalPath(cacheDir, local string) (string, error) {
	if strings.TrimSpace(cacheDir) == "" {
		return "", fmt.Errorf("%w: empty cache directory", ErrGalleryLocalPath)
	}
	root, err := filepath.Abs(cacheDir)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrGalleryLocalPath, err)
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrGalleryLocalPath, err)
	}
	candidate, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(local)))
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrGalleryLocalPath, err)
	}
	relative, err := filepath.Rel(root, candidate)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
		return "", fmt.Errorf("%w: file escapes cache", ErrGalleryLocalPath)
	}
	info, err := os.Stat(candidate)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrGalleryLocalPath, err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%w: not a regular file", ErrGalleryLocalPath)
	}
	return candidate, nil
}

func galleryImageID(source, artistID, contentHash string) string {
	sum := sha256.Sum256([]byte(source + "\x00" + artistID + "\x00" + contentHash))
	return hex.EncodeToString(sum[:])
}

func galleryImageLess(a, b GalleryImage) bool {
	if a.Favorite != b.Favorite {
		return a.Favorite
	}
	if !a.RecencyAt.Equal(b.RecencyAt) {
		return a.RecencyAt.After(b.RecencyAt)
	}
	return a.ID < b.ID
}
