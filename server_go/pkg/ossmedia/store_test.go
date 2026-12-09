package ossmedia

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTranscodeToWebPAndLocalFallback(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 1200, 900))
	for y := 0; y < 900; y++ {
		for x := 0; x < 1200; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x % 256), G: uint8(y % 256), B: 180, A: 255})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	webpBytes, err := TranscodeToWebP(pngBuf.Bytes(), 600, 82)
	if err != nil {
		t.Fatalf("TranscodeToWebP failed: %v", err)
	}
	if len(webpBytes) < 16 || string(webpBytes[:4]) != "RIFF" || string(webpBytes[8:12]) != "WEBP" {
		t.Fatalf("invalid webp header: %x", webpBytes[:min(16, len(webpBytes))])
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(webpBytes))
	if err != nil {
		t.Fatalf("decode webp config: %v", err)
	}
	if cfg.Width != 600 || cfg.Height != 450 {
		t.Fatalf("expected 600x450, got %dx%d", cfg.Width, cfg.Height)
	}

	tmpDir := t.TempDir()
	store, err := NewStore(Options{
		Driver:            "local",
		LocalDir:          tmpDir,
		LocalPublicPrefix: "/upload/terax-media",
	})
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	u, err := store.PutWebP(context.Background(), "products/test_gpu.webp", webpBytes)
	if err != nil {
		t.Fatalf("PutWebP failed: %v", err)
	}
	if u != "/upload/terax-media/products/test_gpu.webp" {
		t.Fatalf("unexpected url: %s", u)
	}
	if _, err := os.Stat(filepath.Join(tmpDir, "products", "test_gpu.webp")); err != nil {
		t.Fatalf("local webp missing: %v", err)
	}

	rustStore := &Store{opts: Options{
		Driver:            "rustfs",
		PublicBaseURL:     "https://cdn.example.com/terax-media/",
		LocalPublicPrefix: "/upload/terax-media",
	}}
	if !strings.HasPrefix(rustStore.ResolveURL("products/rtx_4090_24g.webp"), "/upload/terax-media/") {
		t.Fatalf("when rustfs client is nil, expected local fallback url")
	}
}
