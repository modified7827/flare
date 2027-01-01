package others

import (
	"html/template"
	"net/http"

	"github.com/gofiber/fiber/v3"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/define"
	"github.com/modified7827/flare/internal/auth"
	"github.com/modified7827/flare/internal/i18n"
	"github.com/modified7827/flare/internal/pool"
	version "github.com/modified7827/flare/third_party/versionkit"
)

func RegisterRouting(e *fiber.App) {
	e.Get(define.SettingPages.Others.Path, pageOthers)
}

func pageOthers(c fiber.Ctx) error {
	options, err := data.GetAllSettingsOptions()
	if err != nil {
		return c.Status(http.StatusInternalServerError).SendString("config error")
	}
	locale := options.Locale
	if locale == "" {
		locale = "zh"
	}
	isLogined := false
	if !define.AppFlags.DisableLoginMode {
		isLogined = auth.CheckUserIsLogin(c)
	} else {
		isLogined = true
	}
	m := pool.GetTemplateMap()
	defer pool.PutTemplateMap(m)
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
	m["PageName"] = "Others"
	m["SettingsPageTitle"] = i18n.T(locale, "settings_page_others")
	m["SettingPages"] = define.SettingPages
	m["OptionTitle"] = options.Title
	m["OptionHideVersion"] = options.HideVersion
	if !options.HideVersion {
		m["Version"] = version.Version
		m["BuildDate"] = version.BuildDate
		m["COMMIT"] = version.Commit
	}
	m["OptionFooter"] = template.HTML(options.Footer)
	return c.Status(http.StatusOK).Render("settings.html", m)
}
