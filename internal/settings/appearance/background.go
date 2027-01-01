package appearance

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/define"
	"github.com/modified7827/flare/internal/auth"
	"github.com/modified7827/flare/internal/formvalue"
	"github.com/modified7827/flare/internal/i18n"
)

// 背景图上传约束：10MB 上限，扩展名白名单 + 内容嗅探双重校验。
const maxBackgroundUploadSize = 10 << 20

var backgroundExts = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".webp": "image/webp",
	".gif":  "image/gif",
}

// backgroundPath 背景文件落在数据目录（与 config.yml 同级），文件名固定，
// 不存在路径穿越面。
func backgroundPath(ext string) string {
	root, err := os.Getwd()
	if err != nil {
		return "background-image" + ext
	}
	return filepath.Join(root, "background-image"+ext)
}

// removeBackgroundFiles 清除全部扩展名变体；切换到 URL 或清除时调用。
func removeBackgroundFiles() {
	for ext := range backgroundExts {
		_ = os.Remove(backgroundPath(ext))
	}
}

// serveBackgroundImage 公开伺服上传的背景图。主页在 PUBLIC 模式下未登录
// 可见，背景图与主页同等暴露面；内容为用户自选壁纸，无额外敏感信息。
func serveBackgroundImage(c fiber.Ctx) error {
	for ext, mime := range backgroundExts {
		path := backgroundPath(ext)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			c.Set("Content-Type", mime)
			c.Set("Cache-Control", "no-cache")
			return c.SendFile(path)
		}
	}
	return fiber.ErrNotFound
}

// updateBackground 处理背景图设置：upload 上传文件 / url 使用外链 / clear 清除。
// 校验失败或保存结果通过重定向 query 通知（与 icon-cache 提示同一模式）。
func updateBackground(c fiber.Ctx) error {
	if auth.PersistentSecurity(c) && !auth.Revalidate(c) {
		return c.Status(http.StatusUnauthorized).SendString("AUTH_REQUIRED")
	}
	target := define.SettingPages.Appearance.Path + "?background="
	fail := func(reason string) error {
		return c.Redirect().Status(http.StatusSeeOther).To(target + reason)
	}

	var value string
	switch strings.TrimSpace(formvalue.Get(c, "action")) {
	case "upload":
		fh, err := c.FormFile("file")
		if err != nil || fh == nil || fh.Size == 0 {
			return fail("invalid")
		}
		if fh.Size > maxBackgroundUploadSize {
			return fail("too-large")
		}
		ext := strings.ToLower(filepath.Ext(fh.Filename))
		if _, ok := backgroundExts[ext]; !ok {
			return fail("invalid")
		}
		src, err := fh.Open()
		if err != nil {
			return fail("err-open")
		}
		defer src.Close()
		// 内容嗅探：扩展名可伪造，前 512 字节必须识别为图片。
		head := make([]byte, 512)
		n, _ := src.Read(head)
		if !strings.HasPrefix(http.DetectContentType(head[:n]), "image/") {
			return fail("invalid")
		}
		if _, err := src.Seek(0, io.SeekStart); err != nil {
			return fail("err-seek")
		}
		dst := backgroundPath(ext)
		tmp := dst + ".tmp"
		out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			return fail("err-tmp")
		}
		_, copyErr := io.Copy(out, src)
		closeErr := out.Close()
		if copyErr != nil || closeErr != nil {
			_ = os.Remove(tmp)
			return fail("err-copy")
		}
		removeBackgroundFiles()
		if err := os.Rename(tmp, dst); err != nil {
			_ = os.Remove(tmp)
			return fail("err-rename")
		}
		value = "/background-image"
	case "url":
		u := strings.TrimSpace(formvalue.Get(c, "url"))
		if u != "" && !data.ValidBackgroundValue(u) {
			return fail("invalid")
		}
		removeBackgroundFiles()
		value = u
	case "clear":
		removeBackgroundFiles()
		value = ""
	default:
		return fail("invalid")
	}

	saved := false
	if err := auth.AuthorizedWrite(c, func() error {
		saved = data.UpdateBackgroundImage(value)
		return nil
	}); err != nil {
		return err
	}
	if !saved {
		return fail("err-save")
	}
	return c.Redirect().Status(http.StatusSeeOther).To(target + "ok")
}

// backgroundNotice 把重定向 query 映射为提示文案；空值/未知值不提示。
func backgroundNotice(locale, code string) string {
	switch code {
	case "ok":
		return i18n.T(locale, "background_notice_ok")
	case "invalid":
		return i18n.T(locale, "background_notice_invalid")
	case "too-large":
		return i18n.T(locale, "background_notice_too_large")
	default:
		if strings.HasPrefix(code, "err-") || code == "error" {
			return i18n.T(locale, "background_notice_error")
		}
	}
	return ""
}
