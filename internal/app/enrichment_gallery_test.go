package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/png"
	"io"
	"net/http"
	"strings"
	"testing"

	enrich "musme/internal/enrichment"
)

// Accepted artist-image answers populate only their exact artist pool and repeat imports do not redownload.
func TestCacheArtistImagePopulatesArtistPoolOnce(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 3))
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	client := &galleryAnswerClient{body: encoded.Bytes()}
	pool := enrich.NewPool(nil)
	answer := enrich.ArtistImage{
		URL: "https://images.example.test/portrait.png", ThumbnailURL: "https://images.example.test/thumb.png",
		Width: 4, Height: 3, Author: "Photographer", License: "CC BY 4.0", SourcePage: "https://source.example.test/artwork",
	}
	service := enrich.NewService(enrich.Config{Cache: enrich.NewMemoryCache(nil), Retry: enrich.RetryConfig{MaxAttempts: 1}})
	if err := service.RegisterArtistImage(galleryProvider{answer: answer}); err != nil {
		t.Fatal(err)
	}
	req := enrich.Request{Identity: enrich.Identity{TrackID: "0123456789abcdef0123456789abcdef", ArtistMBID: "c3e4f1a2-55d0-4d15-9e14-8a281a4a1e2c"}, Title: "Verified Song", Artist: "Verified Artist"}
	result, err := service.ArtistImage(context.Background(), req)
	if err != nil || !result.Found || result.Match.Decision != enrich.AutoApply {
		t.Fatalf("artist image result=%+v err=%v", result, err)
	}
	for i := 0; i < 2; i++ {
		if err := cacheArtistImage(context.Background(), client, pool, "source-a", "artist-a", result); err != nil {
			t.Fatal(err)
		}
	}
	if client.calls != 1 {
		t.Fatalf("downloads=%d", client.calls)
	}
	got := pool.List("source-a", "artist-a")
	if len(got) != 1 || got[0].URL != answer.URL || got[0].Provider != "Wikimedia Commons" {
		t.Fatalf("pool=%+v", got)
	}
	sum := sha256.Sum256(encoded.Bytes())
	if got[0].ContentSHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("hash=%s", got[0].ContentSHA256)
	}
	if pool.List("source-a", "artist-b") != nil || pool.List("source-b", "artist-a") != nil {
		t.Fatal("image escaped its source/artist identity")
	}
}

// Review answers and missing provenance are never promoted into the automatic gallery.
func TestCacheArtistImageRequiresAcceptedProvenance(t *testing.T) {
	client := &galleryAnswerClient{body: []byte("not reached")}
	pool := enrich.NewPool(nil)
	answer := enrich.ArtistImage{URL: "https://images.example.test/portrait.png", Author: "Photographer", License: "CC BY 4.0", SourcePage: "https://source.example.test/artwork"}
	result := enrich.Result[enrich.ArtistImage]{Data: answer, Match: enrich.Match{Decision: enrich.Review}}
	if err := cacheArtistImage(context.Background(), client, pool, "source-a", "artist-a", result); err != nil {
		t.Fatal(err)
	}
	result.Match.Decision = enrich.AutoApply
	result.Provenance.Provider = ""
	if err := cacheArtistImage(context.Background(), client, pool, "source-a", "artist-a", result); err != nil {
		t.Fatal(err)
	}
	if client.calls != 0 || len(pool.List("source-a", "artist-a")) != 0 {
		t.Fatal("unaccepted answer entered gallery")
	}
}

type galleryProvider struct {
	answer enrich.ArtistImage
}

func (p galleryProvider) Info() enrich.ProviderInfo {
	return enrich.ProviderInfo{Name: "Wikimedia Commons"}
}

func (p galleryProvider) ArtistImage(ctx context.Context, req enrich.Request, client enrich.HTTPDoer) (enrich.Answer[enrich.ArtistImage], error) {
	return enrich.Answer[enrich.ArtistImage]{
		Data: p.answer, Candidate: enrich.CandidateIdentity{ArtistMBID: req.Identity.ArtistMBID, Artist: req.Artist},
		Provenance: enrich.Provenance{Provider: "Wikimedia Commons", SourceURL: p.answer.SourcePage}, AnswersRequest: true,
	}, nil
}

type galleryAnswerClient struct {
	body  []byte
	calls int
}

func (c *galleryAnswerClient) Do(req *http.Request) (*http.Response, error) {
	c.calls++
	if !strings.HasPrefix(req.URL.String(), "https://") {
		c.body = []byte("unsafe URL was requested")
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"image/png"}},
		Body:       io.NopCloser(bytes.NewReader(c.body)),
		Request:    req,
	}, nil
}
