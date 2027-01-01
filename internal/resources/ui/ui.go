// Package ui 提供全局共享样式库（tokens / controls / frame）的静态资源路由。
// 源文件维护在 embed/assets/css/ui/，构建时由 build.go 复制到本包 assets 目录。
package ui

import (
	"embed"
	"io/fs"

	"github.com/gofiber/fiber/v3"
	"github.com/modified7827/flare/internal/resources/assets"
)

const _ASSETS_WEB_URI = "/assets/ui"

//go:embed assets
var uiAssets embed.FS

func RegisterRouting(e *fiber.App) {
	if sub, err := fs.Sub(uiAssets, "assets"); err == nil {
		e.Use(_ASSETS_WEB_URI, assets.StaticFS(sub, _ASSETS_WEB_URI))
	}
}
