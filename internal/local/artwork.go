package local

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"io"
	"net/http"
	"os"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
	_ "image/jpeg"
	_ "image/png"
)

const (
	maxCoverBytes  = 64 << 20
	maxCoverPixels = 40 << 20
)

type coverInfo struct {
	ext        string
	width      int
	height     int
	sha256     string
	perceptual uint64
}

type coverCandidate struct {
	path string
	rank int
}

func readCoverFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, maxCoverBytes+1))
}

func inspectCover(data []byte) (coverInfo, error) {
	if len(data) == 0 || len(data) > maxCoverBytes {
		return coverInfo{}, fmt.Errorf("invalid cover size")
	}
	var ext string
	switch http.DetectContentType(data) {
	case "image/jpeg":
		ext = "jpg"
	case "image/png":
		ext = "png"
	case "image/webp":
		ext = "webp"
	default:
		return coverInfo{}, fmt.Errorf("unsupported cover content")
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 || int64(config.Width)*int64(config.Height) > maxCoverPixels {
		return coverInfo{}, fmt.Errorf("invalid cover dimensions")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return coverInfo{}, fmt.Errorf("corrupt cover: %w", err)
	}
	sum := sha256.Sum256(data)
	return coverInfo{
		ext: ext, width: config.Width, height: config.Height,
		sha256: hex.EncodeToString(sum[:]), perceptual: coverPerceptualHash(img),
	}, nil
}

func coverPerceptualHash(img image.Image) uint64 {
	small := image.NewRGBA(image.Rect(0, 0, 9, 8))
	draw.ApproxBiLinear.Scale(small, small.Bounds(), img, img.Bounds(), draw.Src, nil)
	var hash uint64
	for y := range 8 {
		for x := range 8 {
			left, right := coverLuma(small.At(x, y)), coverLuma(small.At(x+1, y))
			hash <<= 1
			if right > left {
				hash |= 1
			}
		}
	}
	return hash
}

func coverLuma(c color.Color) int {
	r, g, b, _ := c.RGBA()
	return int((299*r + 587*g + 114*b) / 1000)
}
