package enrichment

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Only verified image bytes with matching dimensions, creator and license enter the artist pool.
func TestCacheArtistImageVerifiesBytesAndIdentity(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	requests := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(encoded.Bytes())
	}))
	defer srv.Close()
	client := &HTTPClient{client: srv.Client(), maxBody: 8 << 20, allowHTTP: true}
	pool := NewPool(nil)
	answer := ArtistImage{
		URL: srv.URL + "/portrait.png", ThumbnailURL: srv.URL + "/thumb.png",
		Width: 3, Height: 2, Author: "Photographer", License: "CC BY 4.0", SourcePage: srv.URL + "/source",
	}
	got, err := CacheArtistImage(context.Background(), client, pool, "source-a", "artist-a", "Wikimedia Commons", answer)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(encoded.Bytes())
	if got.ContentSHA256 != hex.EncodeToString(sum[:]) || got.LocalPath != "" || got.Kind != GalleryAvatar {
		t.Fatalf("imported=%+v", got)
	}
	if got.Provenance.Author != answer.Author || got.Provenance.License != answer.License || got.Provenance.Native {
		t.Fatalf("provenance=%+v", got.Provenance)
	}
	if requests != 1 {
		t.Fatalf("requests=%d", requests)
	}
	listed := pool.List("source-a", "artist-a")
	if len(listed) != 1 || listed[0].Creator != answer.Author || listed[0].License != answer.License {
		t.Fatalf("pool=%+v", listed)
	}
	if pool.List("source-a", "artist-b") != nil || pool.List("source-b", "artist-a") != nil {
		t.Fatal("import exposed the image to another identity")
	}
}

// Invalid content, oversized responses and provider dimension mismatches never enter the pool.
func TestCacheArtistImageRejectsUnverifiedContent(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		body []byte
		max  int64
		edit func(*ArtistImage)
	}{
		{name: "html", body: []byte("<html>not an image</html>")},
		{name: "truncated png", body: encoded.Bytes()[:encoded.Len()/2]},
		{name: "oversized", body: encoded.Bytes(), max: 32},
		{name: "dimension mismatch", body: encoded.Bytes(), edit: func(a *ArtistImage) { a.Width = 4 }},
		{name: "missing creator", body: encoded.Bytes(), edit: func(a *ArtistImage) { a.Author = "" }},
		{name: "missing license", body: encoded.Bytes(), edit: func(a *ArtistImage) { a.License = "" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write(test.body)
			}))
			defer srv.Close()
			max := test.max
			if max == 0 {
				max = 8 << 20
			}
			client := &HTTPClient{client: srv.Client(), maxBody: max, allowHTTP: true}
			answer := ArtistImage{URL: srv.URL + "/image", Width: 3, Height: 2, Author: "Photographer", License: "CC BY 4.0", SourcePage: srv.URL + "/source"}
			if test.edit != nil {
				test.edit(&answer)
			}
			pool := NewPool(nil)
			if _, err := CacheArtistImage(context.Background(), client, pool, "source-a", "artist-a", "Wikimedia Commons", answer); err == nil {
				t.Fatal("unverified image was accepted")
			}
			if got := pool.List("source-a", "artist-a"); len(got) != 0 {
				t.Fatalf("rejected image changed pool: %+v", got)
			}
		})
	}
}

// Insecure or malformed provider URLs are rejected before any image request.
func TestCacheArtistImageRejectsURLsBeforeDownload(t *testing.T) {
	for _, test := range []struct {
		name string
		edit func(*ArtistImage)
	}{
		{name: "image", edit: func(a *ArtistImage) { a.URL = "http://images.example.test/portrait.png" }},
		{name: "thumbnail", edit: func(a *ArtistImage) { a.ThumbnailURL = "http://images.example.test/thumb.png" }},
		{name: "source", edit: func(a *ArtistImage) { a.SourcePage = "http://source.example.test/artwork" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := &galleryCountingDoer{}
			pool := NewPool(nil)
			answer := ArtistImage{URL: "https://images.example.test/portrait.png", ThumbnailURL: "https://images.example.test/thumb.png", Author: "Photographer", License: "CC BY 4.0", SourcePage: "https://source.example.test/artwork"}
			test.edit(&answer)
			if _, err := CacheArtistImage(context.Background(), client, pool, "source-a", "artist-a", "Wikimedia Commons", answer); err == nil {
				t.Fatal("invalid URL was accepted")
			}
			if client.calls != 0 || len(pool.List("source-a", "artist-a")) != 0 {
				t.Fatal("invalid URL caused a download or pool change")
			}
		})
	}
}

type galleryCountingDoer struct {
	calls int
}

func (c *galleryCountingDoer) Do(req *http.Request) (*http.Response, error) {
	c.calls++
	return nil, context.Canceled
}

// A canceled import neither downloads the image nor changes the pool.
func TestCacheArtistImageHonorsCancellation(t *testing.T) {
	requests := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests++ }))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	client := &HTTPClient{client: srv.Client(), maxBody: 8 << 20, allowHTTP: true}
	pool := NewPool(nil)
	answer := ArtistImage{URL: srv.URL + "/image", Author: "Photographer", License: "CC BY 4.0", SourcePage: srv.URL + "/source"}
	if _, err := CacheArtistImage(ctx, client, pool, "source-a", "artist-a", "Wikimedia Commons", answer); err == nil || !strings.Contains(err.Error(), "canceled") {
		t.Fatalf("err=%v", err)
	}
	if requests != 0 || len(pool.List("source-a", "artist-a")) != 0 {
		t.Fatal("canceled import performed work")
	}
}
