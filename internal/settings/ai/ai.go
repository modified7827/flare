// Package ai 提供「AI 集成」设置页：第三方 API 开关、令牌展示与重新生成。
// 令牌本体由 internal/api 管理（文件持久化或 FLARE_API_TOKEN 环境变量覆盖）。
package ai

import (
	"html/template"
	"net/http"

	"github.com/gofiber/fiber/v3"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/define"
	"github.com/modified7827/flare/internal/api"
	"github.com/modified7827/flare/internal/auth"
	"github.com/modified7827/flare/internal/i18n"
	"github.com/modified7827/flare/internal/pool"
	version "github.com/modified7827/flare/third_party/versionkit"
)

// TokenRefreshPath 是令牌重新生成动作路径（POST，走常规 CSRF 防护）。
const TokenRefreshPath = "/settings/ai/api-token/refresh"

func RegisterRouting(e *fiber.App) {
	e.Get(define.SettingPages.AI.Path, auth.AuthRequired, pageAI)
	e.Post(define.SettingPages.AI.Path, auth.AuthRequired, updateAIOptions)
	e.Post(TokenRefreshPath, auth.AuthRequired, refreshAPIToken)
}

func pageAI(c fiber.Ctx) error {
	options, err := data.GetAllSettingsOptions()
	if err != nil {
		return c.Status(http.StatusInternalServerError).SendString("config error")
	}
	locale := options.Locale
	if locale == "" {
		locale = "zh"
	}
	isLogined := true
	if !define.AppFlags.DisableLoginMode {
		isLogined = auth.CheckUserIsLogin(c)
	}
	m := pool.GetTemplateMap()
	defer pool.PutTemplateMap(m)
	if auth.PersistentSecurity(c) {
		m["SecurityCSRFToken"] = auth.CSRFToken(c)
	}
	m["Locale"] = locale
	m["DebugMode"] = define.AppFlags.DebugMode
	m["DisableLoginMode"] = define.AppFlags.DisableLoginMode
	m["UserIsLogin"] = isLogined
	m["UserName"] = auth.GetUserName(c)
	m["LoginDate"] = auth.GetUserLoginDate(c)
	m["PageInlineStyle"] = define.GetPageInlineStyle()
	m["ThemeMode"] = define.GetThemeMode()
	m["PageAppearance"] = define.GetAppBodyStyle()
	m["SettingsURI"] = define.RegularPages.Settings.Path
	m["LoginURI"] = define.MiscPages.Login.Path
	m["LogoutURI"] = define.MiscPages.Logout.Path
	m["PageName"] = "AI"
	m["SettingsPageTitle"] = i18n.T(locale, "settings_page_ai")
	m["SettingPages"] = define.SettingPages
	m["OptionTitle"] = options.Title
	m["OptionHideVersion"] = options.HideVersion
	if !options.HideVersion {
		m["Version"] = version.Version
		m["BuildDate"] = version.BuildDate
		m["COMMIT"] = version.Commit
	}
	m["OptionFooter"] = template.HTML(options.Footer)
	m["APIEnabled"] = options.EnableAPI
	token, fromEnv, tokenErr := api.TokenForDisplay()
	m["APIToken"] = token
	m["APITokenFromEnv"] = fromEnv
	m["APITokenError"] = tokenErr != nil
	if c.Query("notice") == "token" {
		m["APINotice"] = true
	}
	return c.Status(http.StatusOK).Render("settings.html", m)
}

func updateAIOptions(c fiber.Ctx) error {
	var body struct {
		EnableAPI bool `form:"enable-api"`
	}
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(http.StatusForbidden).JSON("提交数据缺失")
	}
	if !data.UpdateAPIEnabled(body.EnableAPI) {
		return c.Status(http.StatusInternalServerError).SendString("save error")
	}
	return pageAI(c)
}

func refreshAPIToken(c fiber.Ctx) error {
	if _, done, err := api.Regenerate(); err == nil && done {
		return c.Redirect().To(define.SettingPages.AI.Path + "?notice=token")
	}
	return c.Redirect().To(define.SettingPages.AI.Path)
}
