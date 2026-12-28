package theme

import (
	"net/http"
	"strings"
	"sync"

	"github.com/gofiber/fiber/v3"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/define"
	"github.com/modified7827/flare/internal/auth"
	"github.com/modified7827/flare/internal/pool"
)

func RegisterRouting(e *fiber.App) {
	e.Get(define.SettingPages.Theme.Path, auth.AuthRequired, pageTheme)
	e.Post(define.SettingPages.Theme.Path, auth.AuthRequired, updateThemes)
}

var updateMu sync.Mutex

func updateThemes(c fiber.Ctx) error {
	updateMu.Lock()
	defer updateMu.Unlock()
	var body struct {
		Theme        string `form:"theme"`
		ThemeMode    string `form:"theme_mode"`
		Accent       string `form:"accent"`
		AccentCustom string `form:"accent_custom"`
		AccentApply  string `form:"accent_apply"`
	}
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(http.StatusForbidden).JSON("提交数据缺失")
	}
	if body.ThemeMode != "" {
		mode := strings.Clone(body.ThemeMode)
		if auth.PersistentSecurity(c) && !auth.Revalidate(c) {
			return c.Status(http.StatusUnauthorized).SendString("AUTH_REQUIRED")
		}
		saved := false
		if err := auth.AuthorizedWrite(c, func() error { saved = data.UpdateThemeMode(mode); return nil }); err != nil {
			return err
		}
		if !saved {
			return c.Status(http.StatusInternalServerError).SendString("Unable to save theme mode")
		}
		define.SetThemeMode(mode)
		return pageTheme(c)
	}
	// 强调色：预设按钮（accent，含空串恢复默认）优先；否则自定义取色器（accent_apply + accent_custom）
	if body.Accent != "" || body.AccentApply != "" {
		// 提交按钮只有被点击才会序列化：预设/恢复默认走 accent，自定义走 accent_apply+accent_custom
		raw := body.Accent
		if body.AccentApply != "" {
			raw = body.AccentCustom
		}
		color := define.NormalizeAccentColor(raw)
		if color == "" && raw != "" && raw != "default" {
			return c.Status(http.StatusBadRequest).SendString("Invalid accent color")
		}
		if raw == "default" {
			color = ""
		}
		if auth.PersistentSecurity(c) && !auth.Revalidate(c) {
			return c.Status(http.StatusUnauthorized).SendString("AUTH_REQUIRED")
		}
		saved := false
		if err := auth.AuthorizedWrite(c, func() error { saved = data.UpdateAccentColor(color); return nil }); err != nil {
			return err
		}
		if !saved {
			return c.Status(http.StatusInternalServerError).SendString("Unable to save accent color")
		}
		define.SetAccentColor(color)
		return pageTheme(c)
	}
	// The form binder borrows PostArgs storage even when Fiber Immutable is enabled.
	// ThemeCurrent survives the request, so retain an owned copy.
	theme := strings.Clone(body.Theme)
	if !define.IsKnownTheme(theme) {
		return c.Status(http.StatusBadRequest).SendString("Unknown theme")
	}
	if auth.PersistentSecurity(c) && !auth.Revalidate(c) {
		return c.Status(http.StatusUnauthorized).SendString("AUTH_REQUIRED")
	}
	saved := false
	if err := auth.AuthorizedWrite(c, func() error { saved = data.UpdateThemeName(theme); return nil }); err != nil {
		return err
	}
	if !saved {
		return c.Status(http.StatusInternalServerError).SendString("Unable to save theme; previous theme remains active")
	}
	define.SetTheme(theme)
	return pageTheme(c)
}

func pageTheme(c fiber.Ctx) error {
	themes := define.ThemePalettes
	options, err := data.GetAllSettingsOptions()
	if err != nil {
		return c.Status(http.StatusInternalServerError).SendString("config error")
	}
	locale := options.Locale
	if locale == "" {
		locale = "zh"
	}
	m := pool.GetTemplateMap()
	if auth.PersistentSecurity(c) {
		m["SecurityCSRFToken"] = auth.CSRFToken(c)
	}
	defer pool.PutTemplateMap(m)
	m["Locale"] = locale
	m["DebugMode"] = define.AppFlags.DebugMode
	m["PageInlineStyle"] = define.GetPageInlineStyle()
	m["PageAppearance"] = define.GetAppBodyStyle()
	m["SettingsURI"] = define.RegularPages.Settings.Path
	m["PageName"] = "Theme"
	m["SettingPages"] = define.SettingPages
	m["Themes"] = themes
	m["ThemeMode"] = define.GetThemeMode()
	m["AccentColor"] = define.AccentColorCurrent
	m["AccentPresets"] = define.AccentPresets
	// 自定义取色圆圈的选中态：当前强调色存在且不匹配任何预设色时，
	// 说明生效的是自定义颜色，圆圈需显示与预设一致的选中环
	customActive := define.AccentColorCurrent != ""
	for _, preset := range define.AccentPresets {
		if define.AccentColorCurrent == preset.Color {
			customActive = false
			break
		}
	}
	m["AccentCustomActive"] = customActive
	m["OptionTitle"] = options.Title
	return c.Status(http.StatusOK).Render("settings.html", m)
}
