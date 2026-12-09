package ossmedia

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/gen2brain/webp"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// Options 描述 TeraX 媒体对象存储配置（支持 RustFS/S3 与本地磁盘双落盘与 CDN 公开加速）。
type Options struct {
	Driver            string // "rustfs" | "local"
	Endpoint          string // 如 "https://oss.example.com"
	PublicBaseURL     string // 如 "https://cdn.example.com/terax-media"
	Bucket            string // 如 "terax-media"
	Region            string // 如 "us-east-1"
	AccessKey         string
	SecretKey         string
	UseSSL            bool
	LocalDir          string // 本地镜像目录，如 "../server_data/shared/uploads/terax-media"
	LocalPublicPrefix string // 本地回退访问前缀，如 "/upload/terax-media"
}

// Store 封装 WebP 转码、RustFS S3 上传与本地回退。
type Store struct {
	opts   Options
	client *minio.Client
}

// NewStore 构造媒体存储实例；若配置为 rustfs 且凭据齐全则初始化 S3 客户端，否则平滑回退本地磁盘。
func NewStore(opts Options) (*Store, error) {
	if strings.TrimSpace(opts.Driver) == "" {
		opts.Driver = "local"
	}
	if strings.TrimSpace(opts.Region) == "" {
		opts.Region = "us-east-1"
	}
	if strings.TrimSpace(opts.LocalDir) == "" {
		opts.LocalDir = "../server_data/shared/uploads/terax-media"
	}
	if strings.TrimSpace(opts.LocalPublicPrefix) == "" {
		opts.LocalPublicPrefix = "/upload/terax-media"
	}
	s := &Store{opts: opts}
	if strings.EqualFold(opts.Driver, "rustfs") && strings.TrimSpace(opts.Endpoint) != "" && opts.AccessKey != "" && opts.SecretKey != "" {
		cli, err := newS3Client(opts)
		if err != nil {
			return nil, err
		}
		s.client = cli
	}
	return s, nil
}

func newS3Client(opts Options) (*minio.Client, error) {
	ep := strings.TrimSpace(opts.Endpoint)
	useSSL := opts.UseSSL
	if strings.HasPrefix(ep, "https://") {
		useSSL = true
		if u, err := url.Parse(ep); err == nil && u.Host != "" {
			ep = u.Host
		}
	} else if strings.HasPrefix(ep, "http://") {
		useSSL = false
		if u, err := url.Parse(ep); err == nil && u.Host != "" {
			ep = u.Host
		}
	}
	return minio.New(ep, &minio.Options{
		Creds:        credentials.NewStaticV4(opts.AccessKey, opts.SecretKey, ""),
		Secure:       useSSL,
		Region:       opts.Region,
		BucketLookup: minio.BucketLookupPath,
	})
}

// Driver 返回当前实际生效的存储模式（"rustfs" 或 "local"）。
func (s *Store) Driver() string {
	if s != nil && s.client != nil {
		return "rustfs"
	}
	return "local"
}

// PublicBaseURL 返回对外公开加载的基础 URL（优先 CF 加速域名，离线则回退本地静态路径）。
func (s *Store) PublicBaseURL() string {
	if s == nil {
		return "/upload/terax-media"
	}
	if s.client != nil && strings.TrimSpace(s.opts.PublicBaseURL) != "" {
		return strings.TrimRight(strings.TrimSpace(s.opts.PublicBaseURL), "/")
	}
	return strings.TrimRight(strings.TrimSpace(s.opts.LocalPublicPrefix), "/")
}

// ResolveURL 将相对对象键（如 products/rtx_4090_24g.webp）解析为可访问 URL。
func (s *Store) ResolveURL(imageKey string) string {
	k := strings.TrimSpace(imageKey)
	if k == "" {
		return ""
	}
	if strings.HasPrefix(k, "http://") || strings.HasPrefix(k, "https://") || strings.HasPrefix(k, "/") {
		return k
	}
	k = strings.TrimLeft(k, "/")
	return s.PublicBaseURL() + "/" + k
}

// EnsurePublicBucket 幂等创建 RustFS 存储桶并授予匿名只读策略（仅允许 GetObject，禁止列桶与写入）。
func (s *Store) EnsurePublicBucket(ctx context.Context) error {
	if s == nil || s.client == nil {
		return nil
	}
	bucket := strings.TrimSpace(s.opts.Bucket)
	if bucket == "" {
		return errors.New("ossmedia: bucket name is empty")
	}
	exists, err := s.client.BucketExists(ctx, bucket)
	if err != nil {
		return fmt.Errorf("check bucket %q: %w", bucket, err)
	}
	if !exists {
		if err := s.client.MakeBucket(ctx, bucket, minio.MakeBucketOptions{Region: s.opts.Region}); err != nil {
			return fmt.Errorf("create bucket %q: %w", bucket, err)
		}
	}
	policy := fmt.Sprintf(`{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"AWS":["*"]},"Action":["s3:GetObject"],"Resource":["arn:aws:s3:::%s/*"]}]}`, bucket)
	if err := s.client.SetBucketPolicy(ctx, bucket, policy); err != nil {
		return fmt.Errorf("set public-read policy on %q: %w", bucket, err)
	}
	return nil
}

// TranscodeToWebP 将 JPEG/PNG/GIF/WebP 原图高质量缩放并编码为 WebP 字节流（纯 Go / wazero，零 CGO）。
// 解码前先校验宽高与总像素数上限，防止压缩图片解压炸弹耗尽内存。
func TranscodeToWebP(raw []byte, maxWidth int, quality int) ([]byte, error) {
	if len(raw) == 0 {
		return nil, errors.New("ossmedia: empty image payload")
	}
	const (
		maxInputDimension = 8192
		maxInputPixels    = 33_554_432 // 32 MP
	)
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("ossmedia: decode image config: %w", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxInputDimension || cfg.Height > maxInputDimension || int64(cfg.Width)*int64(cfg.Height) > maxInputPixels {
		return nil, fmt.Errorf("ossmedia: image dimensions out of bounds (%dx%d)", cfg.Width, cfg.Height)
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("ossmedia: decode image: %w", err)
	}
	if maxWidth <= 0 {
		maxWidth = 960
	}
	if quality <= 0 || quality > 100 {
		quality = 84
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 || w > maxInputDimension || h > maxInputDimension || int64(w)*int64(h) > maxInputPixels {
		return nil, errors.New("ossmedia: invalid image dimensions")
	}
	maxHeight := maxWidth * 4
	target := img
	if w > maxWidth || h > maxHeight {
		scale := 1.0
		if w > maxWidth {
			scale = float64(maxWidth) / float64(w)
		}
		if float64(h)*scale > float64(maxHeight) {
			scale = float64(maxHeight) / float64(h)
		}
		newW := int(float64(w) * scale)
		newH := int(float64(h) * scale)
		if newW < 1 {
			newW = 1
		}
		if newH < 1 {
			newH = 1
		}
		dst := image.NewRGBA(image.Rect(0, 0, newW, newH))
		draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Over, nil)
		target = dst
	}
	var buf bytes.Buffer
	if err := webp.Encode(&buf, target, webp.Options{Quality: quality}); err != nil {
		return nil, fmt.Errorf("ossmedia: encode webp: %w", err)
	}
	return buf.Bytes(), nil
}

// PutWebP 将 WebP 字节同时写入本地镜像目录，并在启用 RustFS 时上传到对象存储（带长效 CF 缓存头）。
func (s *Store) PutWebP(ctx context.Context, objectKey string, webpBytes []byte) (string, error) {
	cleanKey := sanitizeKey(objectKey)
	if cleanKey == "" {
		return "", errors.New("ossmedia: invalid object key")
	}
	if !strings.HasSuffix(strings.ToLower(cleanKey), ".webp") {
		cleanKey += ".webp"
	}
	// 1. 始终保留本地镜像副本（支持离线回退与本地调试）
	if s.opts.LocalDir != "" {
		localPath := filepath.Join(s.opts.LocalDir, filepath.FromSlash(cleanKey))
		if err := os.MkdirAll(filepath.Dir(localPath), 0o750); err != nil {
			return "", fmt.Errorf("ossmedia: mkdir local dir: %w", err)
		}
		if err := os.WriteFile(localPath, webpBytes, 0o640); err != nil {
			return "", fmt.Errorf("ossmedia: write local webp: %w", err)
		}
	}
	// 2. 启用 RustFS 时推送到远端对象存储
	if s.client != nil {
		uploadCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		_, err := s.client.PutObject(uploadCtx, s.opts.Bucket, cleanKey, bytes.NewReader(webpBytes), int64(len(webpBytes)), minio.PutObjectOptions{
			ContentType:  "image/webp",
			CacheControl: "public, max-age=31536000, immutable",
		})
		if err != nil {
			return "", fmt.Errorf("ossmedia: upload %s to rustfs: %w", cleanKey, err)
		}
	}
	return s.ResolveURL(cleanKey), nil
}

func sanitizeKey(raw string) string {
	clean := path.Clean("/" + strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/"))
	clean = strings.TrimLeft(clean, "/")
	if clean == "" || clean == "." || strings.Contains(clean, "..") {
		return ""
	}
	return clean
}
