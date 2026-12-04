package enrichment

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"strings"
	"time"

	_ "golang.org/x/image/webp"
)

// CacheArtistImage verifies the downloaded bytes before adding a provider's
// already-identified artist image to the source-scoped pool.
func CacheArtistImage(ctx context.Context, client HTTPDoer, pool *Pool, source, artistID, provider string, answer ArtistImage) (GalleryImage, error) {
	if pool == nil || source == "" || artistID == "" || provider == "" {
		return GalleryImage{}, fmt.Errorf("%w: missing gallery identity", ErrInvalidGalleryImage)
	}
	if source != strings.TrimSpace(source) || artistID != strings.TrimSpace(artistID) || provider != strings.TrimSpace(provider) {
		return GalleryImage{}, fmt.Errorf("%w: malformed gallery identity", ErrInvalidGalleryImage)
	}
	if answer.Author == "" || answer.License == "" || answer.SourcePage == "" {
		return GalleryImage{}, fmt.Errorf("%w: creator and license are required", ErrInvalidGalleryImage)
	}
	if err := validateGalleryURL(answer.URL, true); err != nil {
		return GalleryImage{}, fmt.Errorf("%w: image URL: %v", ErrInvalidGalleryImage, err)
	}
	if err := validateGalleryURL(answer.ThumbnailURL, false); err != nil {
		return GalleryImage{}, fmt.Errorf("%w: thumbnail URL: %v", ErrInvalidGalleryImage, err)
	}
	if err := validateGalleryURL(answer.SourcePage, true); err != nil {
		return GalleryImage{}, fmt.Errorf("%w: source page: %v", ErrInvalidGalleryImage, err)
	}
	if err := ctx.Err(); err != nil {
		return GalleryImage{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, answer.URL, nil)
	if err != nil {
		return GalleryImage{}, err
	}
	response, err := client.Do(req)
	if err != nil {
		return GalleryImage{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return GalleryImage{}, HTTPStatusError(response.StatusCode, 0)
	}
	const maxImageBytes = 8 << 20
	data, err := io.ReadAll(io.LimitReader(response.Body, maxImageBytes+1))
	if err != nil {
		return GalleryImage{}, err
	}
	if len(data) > maxImageBytes {
		return GalleryImage{}, ErrBodyTooLarge
	}
	kind := http.DetectContentType(data)
	switch kind {
	case "image/jpeg", "image/png", "image/webp":
	default:
		return GalleryImage{}, fmt.Errorf("%w: unsupported image content %q", ErrInvalidGalleryImage, kind)
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 || int64(config.Width)*int64(config.Height) > 40<<20 {
		return GalleryImage{}, fmt.Errorf("%w: invalid image dimensions", ErrInvalidGalleryImage)
	}
	if answer.Width > 0 && answer.Height > 0 && (config.Width != answer.Width || config.Height != answer.Height) {
		return GalleryImage{}, fmt.Errorf("%w: provider dimensions do not match downloaded bytes", ErrInvalidGalleryImage)
	}
	if _, _, err := image.Decode(bytes.NewReader(data)); err != nil {
		return GalleryImage{}, fmt.Errorf("%w: corrupt image: %v", ErrInvalidGalleryImage, err)
	}
	sum := sha256.Sum256(data)
	stamp := time.Now().UTC()
	image := GalleryImage{
		Source: source, ArtistID: artistID, Kind: GalleryAvatar,
		URL: answer.URL, ThumbnailURL: answer.ThumbnailURL,
		Creator: answer.Author, License: answer.License, SourcePage: answer.SourcePage,
		Provider: provider, ContentSHA256: hex.EncodeToString(sum[:]),
		Width: config.Width, Height: config.Height, AddedAt: stamp, RecencyAt: stamp,
		Provenance: Provenance{Provider: provider, SourceURL: answer.SourcePage, Author: answer.Author, License: answer.License, RetrievedAt: stamp},
	}
	if err := pool.Add(image); err != nil {
		return GalleryImage{}, err
	}
	return image, nil
}
