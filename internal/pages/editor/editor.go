package editor

import (
	"embed"
	"io/fs"
	"log/slog"
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/modified7827/flare/internal/resources/assets"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/define"
	"github.com/modified7827/flare/internal/auth"
)

const _ASSETS_WEB_URI = "/assets/editor"

//go:embed editor-assets
var editorAssets embed.FS

func Init() error {
	recoveries, err := data.EditorRecoveryDirectories()
	if err != nil {
		return err
	}
	for _, path := range recoveries {
		slog.Warn("Editor recovery copies detected; stop writers, preserve current files, and inspect both YAML files before saving", "recovery_path", path)
	}
	return nil
}

func RegisterRouting(e *fiber.App) {
	registerTransfers(e)
	registerEditorClient(e)
	registerEditorDocument(e)
	registerEditorIcon(e)
	if introAssets, err := fs.Sub(editorAssets, "editor-assets"); err == nil {
		e.Use(_ASSETS_WEB_URI, assets.StaticFS(introAssets, _ASSETS_WEB_URI))
	}
	e.Get(define.RegularPages.Editor.Path, auth.AuthRequired, renderLegacy)
	// 表格编辑器是唯一编辑器，旧的 /editor/batch 书签与链接 301 归并到 /editor
	e.Get("/editor/batch", auth.AuthRequired, func(c fiber.Ctx) error {
		return c.Redirect().Status(http.StatusMovedPermanently).To(define.RegularPages.Editor.Path)
	})
	e.Post(define.RegularPages.Editor.Path, auth.AuthRequired, updateData)
}

// Old CSV pages have no revision token and cannot safely overwrite a document.
func updateData(c fiber.Ctx) error {
	return c.Status(http.StatusConflict).JSON(map[string]any{"saved": false, "error": editorText(editorLocale(), "编辑器已升级，请先保留当前内容，再刷新页面后重新编辑。")})
}

func renderLegacy(c fiber.Ctx) error {
	return renderEditorTemplate(c, "editor-legacy.html")
}

func renderEditorTemplate(c fiber.Ctx, name string) error {
	version, err := editorAssetVersion()
	if err != nil {
		return err
	}
	return c.Status(http.StatusOK).Render(name, fiber.Map{"EditorAssetVersion": version, "Locale": editorLocale(), "EditorMessages": editorMessageJSON(editorLocale()), "CSRFToken": auth.CSRFToken(c), "TrustedMode": define.AppFlags.DisableLoginMode, "ThemeMode": define.GetThemeMode(), "PageAppearance": define.GetAppBodyStyle()})
}
