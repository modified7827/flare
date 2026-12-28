package appearance

import (
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/define"
	"github.com/modified7827/flare/config/model"
	"github.com/modified7827/flare/internal/auth"
	"github.com/modified7827/flare/internal/clock"
	"github.com/modified7827/flare/internal/favicon"
	"github.com/modified7827/flare/internal/formvalue"
	"github.com/modified7827/flare/internal/i18n"
	"github.com/modified7827/flare/internal/pool"
)

func RegisterRouting(e *fiber.App) {
	e.Get(define.SettingPages.Appearance.Path, auth.AuthRequired, pageAppearance)
	e.Post(define.SettingPages.Appearance.Path, auth.AuthRequired, updateAppearanceOptions)
	e.Get(define.SettingPages.Advanced.Path, auth.AuthRequired, pageAdvanced)
	e.Post(define.SettingPages.Advanced.Path, auth.AuthRequired, updateAdvancedOptions)
	e.Post(define.SettingPages.Advanced.Path+"/icon-cache/refresh", auth.AuthRequired, refreshIconCache)
	e.Post(define.SettingPages.Appearance.Path+"/background", auth.AuthRequired, updateBackground)
	e.Get("/background-image", serveBackgroundImage)
}

// refreshIconCache 触发一轮手动图标扫描并重定向回外观设置页。
// scope=all 重新抓取全部图标，scope=missing 只抓缺失图标；
// 缺省或非法 scope 一律按 all 处理，防止误用导致语义不明。
// 安全检查与外观设置 POST 一致：持久安全模式下先 Revalidate，再用
// AuthorizedWrite 串行化触发决定。这里虽不写配置，但会触发网络抓取与
// 磁盘写（图标文件与索引），需要同等保护；fn 内只翻转内存单飞标志并
// 启动后台 goroutine，不做渲染或安全操作，符合 AuthorizedWrite 对
// 回调"仅修改数据"的约束。
func refreshIconCache(c fiber.Ctx) error {
	if auth.PersistentSecurity(c) && !auth.Revalidate(c) {
		return c.Status(http.StatusUnauthorized).SendString("AUTH_REQUIRED")
	}
	all := c.Query("scope") != "missing"
	started := false
	offline := define.AppFlags.EnableOfflineMode
	if err := auth.AuthorizedWrite(c, func() error {
		if all {
			started, _ = favicon.RequestRefreshAll()
		} else {
			started, _ = favicon.RequestFetchMissing()
		}
		return nil
	}); err != nil {
		return err
	}
	result := "started"
	wait := 0
	switch {
	case started:
	case offline:
		result = "offline"
	default:
		// 冷却检查先于单飞检查：started=false 时若该按钮冷却剩余为正，
		// 拒绝原因必为冷却；剩余为 0 则必是另一扫描进行中。
		allRemaining, missingRemaining := favicon.ManualCooldowns()
		remaining := allRemaining
		if !all {
			remaining = missingRemaining
		}
		if remaining > 0 {
			result = "cooldown"
			wait = int((remaining + time.Minute - 1) / time.Minute)
		} else {
			result = "running"
		}
	}
	target := define.SettingPages.Advanced.Path + "?icon-cache=" + result
	if wait > 0 {
		target += "&wait=" + strconv.Itoa(wait)
	}
	return c.Redirect().Status(http.StatusSeeOther).To(target)
}

// updateAppearanceOptions 保存基础「界面」页字段；布局微调、时钟、加密链接与
// 图标缓存等进阶字段由 updateAdvancedOptions 负责，本函数不感知也不覆盖。
func updateAppearanceOptions(c fiber.Ctx) error {
	var body struct {
		OptionTitle              string `form:"title"`
		OptionFooter             string `form:"footer"`
		OptionHeader             string `form:"header"`
		OptionOpenAppNewTab      bool   `form:"open-app-newtab"`
		OptionOpenBookmarkNewTab bool   `form:"open-bookmark-newtab"`
		OptionShowTitle          bool   `form:"show-title"`
		OptionGreetings          string `form:"greetings"`
		OptionShowDateTime       bool   `form:"show-datetime"`
		OptionShowApps           bool   `form:"show-apps"`
		OptionShowBookmarks      bool   `form:"show-bookmarks"`
		HideSettingsButton       bool   `form:"hide-settings-button"`
		HideVersion              bool   `form:"hide-version"`
		HideHelpButton           bool   `form:"hide-help-button"`
		ShowSearchComponent      bool   `form:"show-search-component"`
		SearchAutoFocus          bool   `form:"search-auto-focus"`
		Locale                   string `form:"locale"`
	}
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(http.StatusForbidden).JSON("提交数据缺失")
	}
	if body.Locale != "" {
		locale, ok := i18n.ParseLocale(body.Locale)
		if !ok {
			return c.Status(http.StatusBadRequest).SendString(i18n.T(settingsLocale(), "settings_invalid_locale"))
		}
		body.Locale = locale
	}
	var update model.Application
	if err := updateHomepageNavigation(c, &update); err != nil {
		return c.Status(err.Code).SendString(err.Message)
	}

	update.Title = body.OptionTitle
	update.Footer = body.OptionFooter
	update.Header = body.OptionHeader
	update.OpenAppNewTab = body.OptionOpenAppNewTab
	update.OpenBookmarkNewTab = body.OptionOpenBookmarkNewTab
	update.ShowTitle = body.OptionShowTitle
	update.Greetings = body.OptionGreetings
	update.ShowDateTime = body.OptionShowDateTime
	update.ShowApps = body.OptionShowApps
	update.ShowBookmarks = body.OptionShowBookmarks
	update.HideSettingsButton = body.HideSettingsButton
	update.HideHelpButton = body.HideHelpButton
	update.HideVersion = body.HideVersion
	update.ShowSearchComponent = body.ShowSearchComponent
	update.DisabledSearchAutoFocus = !body.SearchAutoFocus
	if body.Locale != "" {
		update.Locale = body.Locale
	}
	return saveSettingsThenRender(c, func() bool { return data.UpdateAppearance(update) }, pageAppearance)
}

// updateAdvancedOptions 保存「高级」页字段：布局微调、时钟、加密链接与图标缓存。
// 子解析器均从存量合并，未提交的字段保持原值。
func updateAdvancedOptions(c fiber.Ctx) error {
	var body struct {
		EnableEncryptedLink bool   `form:"enable-encrypted-link"`
		IconMode            string `form:"icon-mode"`
		IconRefreshDays     int    `form:"icon-refresh-days"`
		IconRetryHours      int    `form:"icon-retry-hours"`
	}
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(http.StatusForbidden).JSON("提交数据缺失")
	}
	var update model.Application
	if err := updateHomepageTypography(c, &update); err != nil {
		return c.Status(err.Code).SendString(err.Message)
	}
	if err := updateHomepageNavigation(c, &update); err != nil {
		return c.Status(err.Code).SendString(err.Message)
	}
	if err := updateClockOptions(c, &update); err != nil {
		return c.Status(err.Code).SendString(err.Message)
	}

	update.EnableEncryptedLink = body.EnableEncryptedLink
	requestIconMode := strings.ToUpper(body.IconMode)
	if requestIconMode != "DEFAULT" && requestIconMode != "FILLING" {
		update.IconMode = "DEFAULT"
	} else {
		update.IconMode = requestIconMode
	}
	update.IconRefreshDays = favicon.DefaultIconRefreshDays
	if body.IconRefreshDays >= 1 && body.IconRefreshDays <= favicon.MaxIconRefreshDays {
		update.IconRefreshDays = body.IconRefreshDays
	}
	update.IconRetryHours = favicon.DefaultIconRetryHours
	if body.IconRetryHours >= 1 && body.IconRetryHours <= favicon.MaxIconRetryHours {
		update.IconRetryHours = body.IconRetryHours
	}
	return saveSettingsThenRender(c, func() bool { return data.UpdateAdvancedAppearance(update) }, pageAdvanced)
}

func saveSettingsThenRender(c fiber.Ctx, save func() bool, render func(fiber.Ctx) error) error {
	if auth.PersistentSecurity(c) && !auth.Revalidate(c) {
		return c.Status(http.StatusUnauthorized).SendString("AUTH_REQUIRED")
	}
	saved := false
	if err := auth.AuthorizedWrite(c, func() error { saved = save(); return nil }); err != nil {
		return err
	}
	if !saved {
		return c.Status(http.StatusInternalServerError).SendString("unable to save settings")
	}
	return render(c)
}

func pageAppearance(c fiber.Ctx) error {
	return renderSettingsPage(c, "Appearance")
}

func pageAdvanced(c fiber.Ctx) error {
	return renderSettingsPage(c, "Advanced")
}

func renderSettingsPage(c fiber.Ctx, pageName string) error {
	options, err := data.GetAllSettingsOptions()
	if err != nil {
		return c.Status(http.StatusInternalServerError).SendString("config error")
	}
	IconModeDefault := options.IconMode == "DEFAULT"
	IconModeFilling := options.IconMode == "FILLING"
	m := pool.GetTemplateMap()
	if auth.PersistentSecurity(c) {
		m["SecurityCSRFToken"] = auth.CSRFToken(c)
	}
	defer pool.PutTemplateMap(m)
	m["DebugMode"] = define.AppFlags.DebugMode
	m["PageInlineStyle"] = define.GetPageInlineStyle()
	m["ThemeMode"] = define.GetThemeMode()
	m["PageName"] = pageName
	m["PageAppearance"] = define.GetAppBodyStyle()
	m["SettingPages"] = define.SettingPages
	m["SettingsURI"] = define.RegularPages.Settings.Path
	m["OptionNavigationTextSize"] = "standard"
	m["OptionTitleSize"] = "standard"
	m["OptionHideAppDescriptions"] = false
	if options.Homepage != nil {
		if options.Homepage.NavigationTextSize == "larger" || options.Homepage.NavigationTextSize == "large" {
			m["OptionNavigationTextSize"] = options.Homepage.NavigationTextSize
		}
		if options.Homepage.TitleSize == "compact" || options.Homepage.TitleSize == "prominent" {
			m["OptionTitleSize"] = options.Homepage.TitleSize
		}
		m["OptionHideAppDescriptions"] = options.Homepage.HideAppDescriptions
	}
	m["OptionMobileBookmarkLayout"] = "single"
	if options.Homepage != nil && options.Homepage.MobileBookmarkLayout == "compact" {
		m["OptionMobileBookmarkLayout"] = "compact"
	}
	m["OptionTitle"] = options.Title
	m["OptionBackgroundImage"] = options.BackgroundImage
	m["BackgroundNotice"] = backgroundNotice(options.Locale, c.Query("background"))
	m["OptionFooter"] = template.HTML(options.Footer)
	m["OptionHeader"] = template.HTML(options.Header)
	m["OptionOpenAppNewTab"] = options.OpenAppNewTab
	m["OptionOpenBookmarkNewTab"] = options.OpenBookmarkNewTab
	m["OptionShowTitle"] = options.ShowTitle
	m["OptionGreetings"] = options.Greetings
	m["OptionShowDateTime"] = options.ShowDateTime
	m["OptionShowApps"] = options.ShowApps
	m["OptionShowBookmarks"] = options.ShowBookmarks
	m["OptionHideSettingsButton"] = options.HideSettingsButton
	m["OptionHideHelpButton"] = options.HideHelpButton
	m["OptionHideVersion"] = options.HideVersion
	m["OptionEnableEncryptedLink"] = options.EnableEncryptedLink
	m["ShowSearchComponent"] = options.ShowSearchComponent
	m["OptionSearchAutoFocus"] = !options.DisabledSearchAutoFocus
	m["OptionIconModeDefault"] = IconModeDefault
	m["OptionIconModeFilling"] = IconModeFilling
	m["OptionIconRefreshDays"] = favicon.DefaultIconRefreshDays
	if options.IconRefreshDays >= 1 && options.IconRefreshDays <= favicon.MaxIconRefreshDays {
		m["OptionIconRefreshDays"] = options.IconRefreshDays
	}
	m["OptionIconRetryHours"] = favicon.DefaultIconRetryHours
	if options.IconRetryHours >= 1 && options.IconRetryHours <= favicon.MaxIconRetryHours {
		m["OptionIconRetryHours"] = options.IconRetryHours
	}
	m["IconCacheCached"], m["IconCacheFailed"] = favicon.Stats()
	allRemaining, missingRemaining := favicon.ManualCooldowns()
	m["IconCacheAllCooldownMinutes"] = int((allRemaining + time.Minute - 1) / time.Minute)
	m["IconCacheMissingCooldownMinutes"] = int((missingRemaining + time.Minute - 1) / time.Minute)
	// 提示条在 Go 侧拼好最终文案：cooldown 提示带分钟数插值，与其余键
	// 无参数的纯翻译不同，统一预组合后模板只需输出字符串（同 weather 的
	// TestResult 模式）。
	switch c.Query("icon-cache") {
	case "started":
		m["IconCacheNotice"] = i18n.T(options.Locale, "icon_cache_notice_started")
	case "running":
		m["IconCacheNotice"] = i18n.T(options.Locale, "icon_cache_notice_running")
	case "offline":
		m["IconCacheNotice"] = i18n.T(options.Locale, "icon_cache_notice_offline")
	case "cooldown":
		wait, err := strconv.Atoi(c.Query("wait"))
		if err != nil || wait < 1 {
			wait = 1
		}
		m["IconCacheNotice"] = i18n.Tf(options.Locale, "icon_cache_notice_cooldown", wait)
	}
	resolved := clock.Resolve(options.Clock, options.ShowDateTime)
	m["ClockDynamic"] = resolved.Options.Dynamic
	m["ClockSeconds"] = resolved.Options.ShowSeconds()
	m["ClockMode"] = resolved.Options.TimezoneMode
	m["ClockTimezone"] = resolved.Options.Timezone
	m["ClockServerZone"] = time.Local.String()
	m["ClockServerTime"] = time.Now().Format("2006-01-02 15:04:05 MST")
	// 仅高级页内联时钟预览脚本；基础页与其他设置页一样不含脚本、不带头。
	if pageName == "Advanced" && !define.AppFlags.DisableCSP {
		c.Set("Content-Security-Policy", clock.SettingsPolicy())
	}
	m["OptionLocale"] = options.Locale
	m["BookmarkLayout"] = "groups"
	if options.Homepage != nil && options.Homepage.BookmarkLayout == "sections" {
		m["BookmarkLayout"] = "sections"
	}
	m["DesktopColumnChoices"] = []string{"4", "5", "6", "8"}
	m["DesktopColumns"] = ""
	if options.Homepage != nil {
		m["DesktopColumns"] = options.Homepage.DesktopColumns
	}
	m["CategoryNavigation"] = "all"
	if options.Homepage != nil && options.Homepage.CategoryNavigation != "" {
		m["CategoryNavigation"] = options.Homepage.CategoryNavigation
	}
	m["DefaultCategory"] = ""
	if options.Homepage != nil {
		m["DefaultCategory"] = options.Homepage.DefaultCategory
	}
	m["NavSort"] = "manual"
	if options.Homepage != nil && options.Homepage.NavSort != "" {
		m["NavSort"] = options.Homepage.NavSort
	}
	// 默认分类下拉需要分类清单；设置页仅管理员可达，读取全量视图。
	_, categoryView, viewErr := data.LoadNavigationViews(false, true, true, false)
	if viewErr == nil {
		m["BookmarkCategories"] = categoryView.Categories()
	}
	m["Locale"] = options.Locale
	return c.Status(http.StatusOK).Render("settings.html", m)
}

func settingsLocale() string {
	options, err := data.GetAllSettingsOptions()
	if err != nil {
		return "zh"
	}
	return options.Locale
}

func updateHomepageTypography(c fiber.Ctx, update *model.Application) *fiber.Error {
	// Copy existing options so older forms cannot erase newer preferences.
	layout, textSize, titleSize, hideDesc := formvalue.Get(c, "mobile-bookmark-layout"), formvalue.Get(c, "navigation-text-size"), formvalue.Get(c, "title-size"), formvalue.Get(c, "hide-app-descriptions")
	if layout != "" || textSize != "" || titleSize != "" || hideDesc != "" {
		existing, err := data.GetAllSettingsOptions()
		if err != nil {
			return fiber.NewError(http.StatusInternalServerError, "config error")
		}
		homepage := model.HomepageOptions{}
		if existing.Homepage != nil {
			homepage = *existing.Homepage
		}
		if layout != "" {
			homepage.MobileBookmarkLayout = layout
		}
		if textSize != "" {
			homepage.NavigationTextSize = textSize
		}
		if titleSize != "" {
			homepage.TitleSize = titleSize
		}
		if hideDesc != "" {
			if hideDesc != "0" && hideDesc != "1" {
				return fiber.NewError(http.StatusBadRequest, "invalid description visibility")
			}
			homepage.HideAppDescriptions = hideDesc == "1"
		}
		if err := homepage.Validate(); err != nil {
			return fiber.NewError(http.StatusBadRequest, err.Error())
		}
		update.Homepage = &homepage
	}

	return nil
}

func updateHomepageNavigation(c fiber.Ctx, update *model.Application) *fiber.Error {
	if mode, columns, bookmarkLayout, navSort := formvalue.Get(c, "category-navigation"), formvalue.Get(c, "desktop-columns"), formvalue.Get(c, "bookmark-layout"), formvalue.Get(c, "nav-sort"); mode != "" || columns != "" || bookmarkLayout != "" || navSort != "" {
		existing, err := data.GetAllSettingsOptions()
		if err != nil {
			return fiber.NewError(http.StatusInternalServerError, "config error")
		}
		homepage := model.HomepageOptions{}
		if existing.Homepage != nil {
			homepage = *existing.Homepage
		}
		if update.Homepage != nil {
			homepage = *update.Homepage
		}
		if bookmarkLayout != "" {
			homepage.BookmarkLayout = bookmarkLayout
		}
		// 折叠分组功能已移除：存量 collapse 配置在下次保存时归位默认，
		// 避免 Validate 拒绝导致整个表单无法保存。
		if homepage.CategoryNavigation == "collapse" {
			homepage.CategoryNavigation = ""
		}
		if mode != "" {
			homepage.CategoryNavigation = mode
		}
		if navSort != "" {
			homepage.NavSort = navSort
		}
		// 仅在表单确实携带该字段时写回，缺省字段不清空存量配置。
		if c.Request().PostArgs().Has("default-category") {
			homepage.DefaultCategory = formvalue.Get(c, "default-category")
		}
		if columns != "" {
			if columns == "legacy" {
				homepage.DesktopColumns = ""
			} else {
				homepage.DesktopColumns = columns
			}
		}
		if err := homepage.Validate(); err != nil {
			return fiber.NewError(http.StatusBadRequest, err.Error())
		}
		update.Homepage = &homepage
	}

	return nil
}

func updateClockOptions(c fiber.Ctx, update *model.Application) *fiber.Error {
	// Missing fields from older forms must not erase existing clock preferences.
	if formvalue.Get(c, "clock-timezone-mode") != "" {
		dynamic, seconds := formvalue.Get(c, "clock-dynamic"), formvalue.Get(c, "clock-seconds")
		if (dynamic != "0" && dynamic != "1") || (seconds != "0" && seconds != "1") {
			return fiber.NewError(http.StatusBadRequest, "invalid clock options")
		}
		showSeconds := seconds == "1"
		update.Clock = &model.ClockOptions{Dynamic: dynamic == "1", Seconds: &showSeconds, TimezoneMode: formvalue.Get(c, "clock-timezone-mode"), Timezone: strings.TrimSpace(formvalue.Get(c, "clock-timezone"))}
		if err := clock.Validate(*update.Clock); err != nil {
			return fiber.NewError(http.StatusBadRequest, err.Error())
		}
	}

	return nil
}
