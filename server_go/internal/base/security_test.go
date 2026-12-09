package base

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"image/png"
	"io"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"terax_server/config"
)

func TestSecurityClientIPTrustBoundary(t *testing.T) {
	prevCF := config.C.App.TrustCloudflareProxies
	prevProxies := config.C.App.TrustedProxies
	t.Cleanup(func() {
		config.C.App.TrustCloudflareProxies = prevCF
		config.C.App.TrustedProxies = prevProxies
	})

	// 默认模式：仅信任本机回环，禁止 Cloudflare 出口伪造 X-Forwarded-For
	config.C.App.TrustedProxies = nil
	config.C.App.TrustCloudflareProxies = false
	defaultRouter := gin.New()
	if err := defaultRouter.SetTrustedProxies(TrustedProxyCIDRs()); err != nil {
		t.Fatal(err)
	}
	defaultRouter.GET("/", func(c *gin.Context) { c.String(200, c.ClientIP()) })
	reqCF := httptest.NewRequest("GET", "/", nil)
	reqCF.RemoteAddr = "172.71.218.237:1234"
	reqCF.Header.Set("X-Forwarded-For", "1.1.1.1")
	recCF := httptest.NewRecorder()
	defaultRouter.ServeHTTP(recCF, reqCF)
	if recCF.Body.String() != "172.71.218.237" {
		t.Fatalf("default mode should not trust CF IP without opt-in, got=%s", recCF.Body.String())
	}

	// 显式开启 Cloudflare 代理模式：跳过可信 CF 段取真实客户端 IP
	config.C.App.TrustCloudflareProxies = true
	router := gin.New()
	if err := router.SetTrustedProxies(TrustedProxyCIDRs()); err != nil {
		t.Fatal(err)
	}
	router.GET("/", func(c *gin.Context) { c.String(200, c.ClientIP()) })
	for _, row := range []struct{ peer, forwarded, expected string }{
		{"198.51.100.8:1234", "1.1.1.1", "198.51.100.8"},
		{"127.0.0.1:1234", "1.1.1.1, 198.51.100.8", "198.51.100.8"},
		{"127.0.0.1:1234", "1.1.1.1, 198.51.100.8, 172.71.218.237", "198.51.100.8"},
		{"172.71.218.237:1234", "1.1.1.1, 198.51.100.8", "198.51.100.8"},
		{"[::1]:1234", "2001:db8::8, 2606:4700::1", "2001:db8::8"},
	} {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = row.peer
		req.Header.Set("X-Forwarded-For", row.forwarded)
		req.Header.Set("CF-Connecting-IP", "8.8.8.8")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)
		if recorder.Body.String() != row.expected {
			t.Errorf("peer=%s forwarded=%s got=%s want=%s", row.peer, row.forwarded, recorder.Body.String(), row.expected)
		}
	}
}

func TestSecurityCaptchaContainsOnlyRasterAnswer(t *testing.T) {
	svg, err := generateCaptchaSVG("0123")
	if err != nil {
		t.Fatal(err)
	}
	decoder := xml.NewDecoder(strings.NewReader(svg))
	var encoded string
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if element, ok := token.(xml.StartElement); ok {
			if element.Name.Local == "text" {
				t.Fatal("captcha exposes answer as SVG text")
			}
			for _, attr := range element.Attr {
				if attr.Name.Local == "href" {
					encoded = strings.TrimPrefix(attr.Value, "data:image/png;base64,")
				}
			}
		}
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	raster, err := png.Decode(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if raster.Bounds().Dx() != 120 || raster.Bounds().Dy() != 40 {
		t.Fatalf("invalid captcha size: %v", raster.Bounds())
	}
	darkPixels := 0
	for y := 0; y < 40; y++ {
		for x := 0; x < 120; x++ {
			r, g, b, _ := raster.At(x, y).RGBA()
			if r < 0x8000 && g < 0x8000 && b < 0x8000 {
				darkPixels++
			}
		}
	}
	if darkPixels < 80 {
		t.Fatal("captcha raster contains no visible answer")
	}
}

func TestSecurityUploadRejectsMIMEPathTraversal(t *testing.T) {
	previous := config.C.App.UploadPath
	config.C.App.UploadPath = t.TempDir()
	t.Cleanup(func() { config.C.App.UploadPath = previous })
	for _, contentType := range []string{"image/../../../../target", "application/../../../config.yaml", "image/png\r\nX-Evil: 1"} {
		if _, _, err := saveFile("upload", contentType); err == nil {
			t.Errorf("accepted malicious MIME %q", contentType)
		}
	}
	path, _, err := saveFile("upload", "image/png")
	if err != nil {
		t.Fatal(err)
	}
	relative, err := filepath.Rel(config.C.App.UploadPath, path)
	if err != nil || strings.HasPrefix(relative, "..") || filepath.Ext(path) != ".png" {
		t.Fatalf("invalid upload path: %s %v", path, err)
	}
}

type securityAccountConnector struct {
	query   string
	args    []driver.NamedValue
	failure error
}

func (f *securityAccountConnector) Connect(context.Context) (driver.Conn, error) {
	return &securityAccountConnection{f}, nil
}
func (f *securityAccountConnector) Driver() driver.Driver { return securityAccountDriver{f} }

type securityAccountDriver struct{ fixture *securityAccountConnector }

func (f securityAccountDriver) Open(string) (driver.Conn, error) {
	return &securityAccountConnection{f.fixture}, nil
}

type securityAccountConnection struct{ fixture *securityAccountConnector }

func (*securityAccountConnection) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("no prepare in fixture")
}
func (*securityAccountConnection) Close() error { return nil }
func (*securityAccountConnection) Begin() (driver.Tx, error) {
	return nil, errors.New("no transaction in fixture")
}
func (c *securityAccountConnection) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.fixture.query, c.fixture.args = query, args
	if c.fixture.failure != nil {
		return nil, c.fixture.failure
	}
	return &securityAccountRows{}, nil
}

type securityAccountRows struct{ read bool }

func (*securityAccountRows) Columns() []string { return []string{"user_name"} }
func (*securityAccountRows) Close() error      { return nil }
func (r *securityAccountRows) Next(values []driver.Value) error {
	if r.read {
		return io.EOF
	}
	r.read = true
	values[0] = "admin"
	return nil
}

func TestSecurityLoginLockUsesDatabaseCanonicalAccount(t *testing.T) {
	fixture := &securityAccountConnector{}
	connection := sql.OpenDB(fixture)
	t.Cleanup(func() { connection.Close() })
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: connection, SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	service := NewAuthService(db)
	for _, username := range []string{"admin", "\u00e1dmin", "\u00e0dmin", "\uff41\uff44\uff4d\uff49\uff4e"} {
		canonical, err := service.ResolveLoginAccountName(context.Background(), username)
		if err != nil || AdminLoginAcctDim(canonical) != "acct:admin" {
			t.Fatalf("username=%s canonical=%s err=%v", username, canonical, err)
		}
		if !strings.Contains(fixture.query, "`user_name` = ?") || len(fixture.args) != 2 || fixture.args[0].Value != username || fixture.args[1].Value != int64(1) {
			t.Fatalf("lookup must use parameterized database comparison: %s %v", fixture.query, fixture.args)
		}
	}
	fixture.failure = errors.New("fixture database failure")
	if _, err := service.ResolveLoginAccountName(context.Background(), "admin"); !errors.Is(err, fixture.failure) {
		t.Fatalf("database failure was hidden: %v", err)
	}
}
