package base

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"terax_server/config"
	"terax_server/pkg/apperr"
	"terax_server/pkg/ossmedia"
	"terax_server/pkg/response"
	"terax_server/pkg/utils"
)

const (
	maxCommonUploadBytes = 10 << 20 // 10 MiB
	maxAvatarUploadBytes = 2 << 20  // 2 MiB
)

// allowedUploadExt 允许的通用文件上传扩展名白名单；严格禁止 HTML/SVG/JS/XML 等可同源脚本执行文件。
var allowedUploadExt = map[string]bool{
	".png":  true,
	".jpg":  true,
	".jpeg": true,
	".webp": true,
	".gif":  true,
	".pdf":  true,
	".txt":  true,
	".csv":  true,
	".xlsx": true,
	".zip":  true,
}

var mimeToSafeExt = map[string]string{
	"image/png":       ".png",
	"image/jpeg":      ".jpg",
	"image/webp":      ".webp",
	"image/gif":       ".gif",
	"application/pdf": ".pdf",
	"text/plain":      ".txt",
	"text/csv":        ".csv",
	"application/zip": ".zip",
	"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet": ".xlsx",
}

// UploadHandler 文件上传 Handler
type UploadHandler struct{}

func NewUploadHandler() *UploadHandler {
	return &UploadHandler{}
}

func isRequestBodyTooLarge(err error) bool {
	if err == nil {
		return false
	}
	var maxErr *http.MaxBytesError
	return errors.As(err, &maxErr) || strings.Contains(err.Error(), "http: request body too large")
}

// Upload POST /common/upload - 单文件上传
func (h *UploadHandler) Upload(c *gin.Context) {
	const maxBody = maxCommonUploadBytes + (1 << 20)
	if c.Request.ContentLength > maxBody {
		response.FailStatus(c, http.StatusRequestEntityTooLarge, 413, "上传文件超过 10MB 上限")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBody)
	file, err := c.FormFile("file")
	if err != nil {
		if isRequestBodyTooLarge(err) {
			response.FailStatus(c, http.StatusRequestEntityTooLarge, 413, "上传文件超过 10MB 上限")
			return
		}
		response.Fail(c, "请选择文件")
		return
	}

	urlPath, safeMime, err := saveValidatedUpload(file, maxCommonUploadBytes)
	if err != nil {
		response.UserError(c, "上传失败", err)
		return
	}

	response.Ok(c, map[string]interface{}{
		"fileName":     urlPath,
		"originalname": filepath.Base(file.Filename),
		"mimetype":     safeMime,
	})
}

// Uploads POST /common/uploads - 多文件上传
func (h *UploadHandler) Uploads(c *gin.Context) {
	const maxBody = 32 << 20
	if c.Request.ContentLength > maxBody {
		response.FailStatus(c, http.StatusRequestEntityTooLarge, 413, "批量上传总大小超过 32MB 上限")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBody)
	form, err := c.MultipartForm()
	if err != nil {
		if isRequestBodyTooLarge(err) {
			response.FailStatus(c, http.StatusRequestEntityTooLarge, 413, "批量上传总大小超过 32MB 上限")
			return
		}
		response.Fail(c, "请选择文件")
		return
	}

	files := form.File["files"]
	if len(files) == 0 {
		response.Fail(c, "请选择文件")
		return
	}
	if len(files) > 20 {
		response.BadRequest(c, "单次最多上传 20 个文件")
		return
	}

	results := make([]map[string]interface{}, 0, len(files))
	for _, file := range files {
		urlPath, safeMime, err := saveValidatedUpload(file, maxCommonUploadBytes)
		if err != nil {
			continue
		}
		results = append(results, map[string]interface{}{
			"fileName":     urlPath,
			"originalname": filepath.Base(file.Filename),
			"mimetype":     safeMime,
		})
	}

	response.Ok(c, results)
}

// saveValidatedUpload 校验体积、白名单扩展名及文件魔数内容后安全落盘，拒绝任何可执行脚本或主动文档。
func saveValidatedUpload(file *multipart.FileHeader, maxBytes int64) (urlPath, detectedMime string, err error) {
	if file == nil {
		return "", "", apperr.BadRequest("请选择文件")
	}
	if file.Size > maxBytes {
		return "", "", apperr.BadRequest("文件大小超出限制")
	}
	savePath, urlPath, err := saveFile(file.Filename, file.Header.Get("Content-Type"))
	if err != nil {
		return "", "", err
	}
	src, err := file.Open()
	if err != nil {
		return "", "", apperr.BadRequest("读取上传文件失败")
	}
	defer src.Close()

	raw, err := io.ReadAll(io.LimitReader(src, maxBytes+1))
	if err != nil {
		return "", "", apperr.BadRequest("读取上传文件失败")
	}
	if int64(len(raw)) > maxBytes {
		return "", "", apperr.BadRequest("文件大小超出限制")
	}
	if len(raw) == 0 {
		return "", "", apperr.BadRequest("文件内容不能为空")
	}

	detectedMime = http.DetectContentType(raw)
	if !isSafeDetectedMIME(filepath.Ext(savePath), detectedMime, raw) {
		return "", "", apperr.BadRequest("文件内容类型不允许上传")
	}

	if err := os.WriteFile(savePath, raw, 0o640); err != nil {
		return "", "", fmt.Errorf("保存文件失败: %w", err)
	}
	return urlPath, detectedMime, nil
}

// saveAvatarWebP 强制校验头像大小并经 WebP 重编码清洗，彻底阻断多态图/HTML/SVG 攻击。
func saveAvatarWebP(file *multipart.FileHeader) (urlPath string, err error) {
	if file == nil {
		return "", apperr.BadRequest("请选择头像文件")
	}
	if file.Size > maxAvatarUploadBytes {
		return "", apperr.BadRequest("头像文件不能超过 2MB")
	}
	src, err := file.Open()
	if err != nil {
		return "", apperr.BadRequest("读取头像文件失败")
	}
	defer src.Close()

	raw, err := io.ReadAll(io.LimitReader(src, maxAvatarUploadBytes+1))
	if err != nil {
		return "", apperr.BadRequest("读取头像文件失败")
	}
	if int64(len(raw)) > maxAvatarUploadBytes || len(raw) == 0 {
		return "", apperr.BadRequest("头像文件大小无效")
	}

	webpBytes, err := ossmedia.TranscodeToWebP(raw, 512, 84)
	if err != nil {
		return "", apperr.BadRequest("仅支持有效的 PNG/JPEG/GIF/WebP 头像图片")
	}

	savePath, urlPath, err := saveFile("avatar.webp", "image/webp")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(savePath, webpBytes, 0o640); err != nil {
		return "", fmt.Errorf("保存头像失败: %w", err)
	}
	return urlPath, nil
}

func isSafeDetectedMIME(ext, detected string, raw []byte) bool {
	lower := strings.ToLower(strings.TrimSpace(detected))
	for _, banned := range []string{"text/html", "image/svg", "application/javascript", "text/javascript", "text/xml", "application/xml", "application/xhtml"} {
		if strings.Contains(lower, banned) {
			return false
		}
	}
	if ext == ".txt" || ext == ".csv" {
		head := strings.ToLower(string(bytes.TrimSpace(raw[:min(len(raw), 512)])))
		if strings.HasPrefix(head, "<html") || strings.HasPrefix(head, "<!doctype") || strings.HasPrefix(head, "<svg") || strings.Contains(head, "<script") {
			return false
		}
		return strings.HasPrefix(lower, "text/plain") || strings.HasPrefix(lower, "application/octet-stream")
	}
	switch ext {
	case ".png":
		return strings.HasPrefix(lower, "image/png")
	case ".jpg", ".jpeg":
		return strings.HasPrefix(lower, "image/jpeg")
	case ".webp":
		return strings.HasPrefix(lower, "image/webp")
	case ".gif":
		return strings.HasPrefix(lower, "image/gif")
	case ".pdf":
		return strings.HasPrefix(lower, "application/pdf")
	case ".zip", ".xlsx":
		return strings.HasPrefix(lower, "application/zip") || strings.HasPrefix(lower, "application/octet-stream")
	default:
		return false
	}
}

// saveFile 生成安全保存路径和 URL 路径（强制扩展名/MIME 白名单，防路径穿越与脚本上传）。
func saveFile(originalName string, contentType string) (savePath, urlPath string, err error) {
	uploadDir := config.C.App.UploadPath
	if uploadDir == "" {
		uploadDir = "uploads"
	}

	ext := strings.ToLower(strings.TrimSpace(filepath.Ext(originalName)))
	if ext == "" && contentType != "" {
		mediaType, _, parseErr := mime.ParseMediaType(contentType)
		if parseErr != nil {
			return "", "", apperr.BadRequest("文件类型无效")
		}
		mapped, ok := mimeToSafeExt[strings.ToLower(strings.TrimSpace(mediaType))]
		if !ok {
			return "", "", apperr.BadRequest("不支持的文件类型")
		}
		ext = mapped
	}
	if !allowedUploadExt[ext] {
		return "", "", apperr.BadRequest("不支持的文件扩展名")
	}

	dateDir := time.Now().Format(utils.TimeFormatDate)
	dir := filepath.Join(uploadDir, dateDir)
	if err = os.MkdirAll(dir, 0o750); err != nil {
		return
	}

	fileName := strings.ReplaceAll(uuid.New().String(), "-", "") + ext
	savePath = filepath.Join(dir, fileName)
	urlPath = fmt.Sprintf("/upload/%s/%s", dateDir, fileName)
	return
}
