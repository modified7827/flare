package favicon

import (
	"net/http"
	"os"
	"regexp"

	fiber "github.com/gofiber/fiber/v3"
)

var iconKeyPattern = regexp.MustCompile(`^[0-9a-f]{16}$`)

// RegisterRoutes 提供本地缓存图标；内容头收紧到只读图片用途。
func RegisterRoutes(e *fiber.App) {
	handler := func(c fiber.Ctx) error {
		key := c.Params("key")
		if !iconKeyPattern.MatchString(key) {
			return c.SendStatus(http.StatusNotFound)
		}
		rec := defaultService.recordByKey(key)
		if rec == nil || rec.Failed || rec.File == "" {
			return c.SendStatus(http.StatusNotFound)
		}
		body, err := os.ReadFile(defaultService.iconPath(rec))
		if err != nil {
			return c.SendStatus(http.StatusNotFound)
		}
		c.Set("Content-Type", rec.ContentType)
		c.Set("X-Content-Type-Options", "nosniff")
		c.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
		c.Set("Cache-Control", "public, max-age=86400")
		return c.Send(body)
	}
	e.Get("/assets/favicons/:key", handler)
	e.Head("/assets/favicons/:key", handler)
}
