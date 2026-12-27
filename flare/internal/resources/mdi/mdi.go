package mdi

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
	"sync"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/static"
	"github.com/soulteary/flare/config/define"
)

var iconMarkupCache map[string]string

// iconCacheMu keeps cache initialization and icon generation consistent with
// concurrent reads of the cache maps and generated files.
var iconCacheMu sync.RWMutex

//go:embed mdi-cheat-sheets
var MdiExampleAssets embed.FS

func Init() error {
	iconCacheMu.Lock()
	defer iconCacheMu.Unlock()

	iconMarkupCache = make(map[string]string)
	return nil
}

func RegisterRouting(e *fiber.App) {
	if mdiExample, err := fs.Sub(MdiExampleAssets, "mdi-cheat-sheets"); err == nil {
		// The index uses relative CSS URLs, which require a directory URL.
		e.Get(define.RegularPages.Icons.Path, func(c fiber.Ctx) error {
			if strings.HasSuffix(c.Path(), "/") {
				return c.Next()
			}
			return c.Redirect().Status(http.StatusFound).To(define.RegularPages.Icons.Path + "/")
		})
		e.Use(define.RegularPages.Icons.Path, static.New("", static.Config{FS: mdiExample, ByteRange: true}))
	}
}

const _EMPTY_ICON = ""

// GetIconSVGByName renders a standalone preview without relying on generated
// asset files or minimum-request mode's inline CSS variables.
func GetIconSVGByName(name string) string {
	icon := iconPath(strings.ToLower(name))
	if icon == "" {
		return _EMPTY_ICON
	}
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="` + icon + `" style="fill: var(--color-primary);"></path></svg>`
}

func GetIconByName(name string) string {
	name = strings.ToLower(name)
	if name == "" {
		return _EMPTY_ICON
	}
	icon := iconPath(name)
	if icon == "" {
		return _EMPTY_ICON
	}
	// 图标始终内联并使用 var(--color-primary) 跟随文字色：
	// 明暗模式自动适配，不存在调色板烧色导致的对比度冲突。
	iconCacheMu.RLock()
	cached, exists := iconMarkupCache[name]
	iconCacheMu.RUnlock()
	if exists {
		return cached
	}
	markup := `<svg viewBox="0 0 24 24"><path d="` + icon + `" style="fill: var(--color-primary);"></path></svg>`
	iconCacheMu.Lock()
	iconMarkupCache[strings.Clone(name)] = markup
	iconCacheMu.Unlock()
	return markup
}
