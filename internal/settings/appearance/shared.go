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
	e.Post(define.SettingPages.Appearance.Path+"/background", auth.AuthRequired, updateBackground)
	e.Get("/background-image", serveBackgroundImage)
	e.Get(define.SettingPages.SettingsHome.Path, auth.AuthRequired, pageSettingsHome)
	e.Post(define.SettingPages.SettingsHome.Path, auth.AuthRequired, updateHomeOptions)
	e.Get(define.SettingPages.SettingsLayout.Path, auth.AuthRequired, pageSettingsLayout)
	e.Post(define.SettingPages.SettingsLayout.Path, auth.AuthRequired, updateLayoutOptions)
	e.Get(define.SettingPages.SettingsBehavior.Path, auth.AuthRequired, pageSettingsBehavior)
	e.Post(define.SettingPages.SettingsBehavior.Path, auth.AuthRequired, updateBehaviorOptions)
	e.Get(define.SettingPages.SettingsIcons.Path, auth.AuthRequired, pageSettingsIcons)
	e.Post(define.SettingPages.SettingsIcons.Path, auth.AuthRequired, updateIconOptions)
	e.Post(define.SettingPages.SettingsIcons.Path+"/icon-cache/refresh", auth.AuthRequired, refreshIconCache)
	// 旧主题/高级页入口永久并入新拆分页。
	e.Get(define.SettingPages.Theme.Path, auth.AuthRequired, redirectToAppearance)
	e.Get(define.SettingPages.Advanced.Path, auth.AuthRequired, redirectToLayout)
}

func redirectToAppearance(c fiber.Ctx) error {
	return c.Redirect().Status(http.StatusFound).To(define.SettingPages.Appearance.Path)
}

func redirectToLayout(c fiber.Ctx) error {
	return c.Redirect().Status(http.StatusFound).To(define.SettingPages.SettingsLayout.Path)
}

// saveMergedThenRender 拆分设置页的统一保存通道：授权写内读取全量配置拷贝，
// 由 mutate 仅改写本页字段，再经 ReplaceSettings 整量持久化——未提交的
// 字段随全量结构原样保留，从机制上杜绝「其他页字段被零值覆盖」。
func saveMergedThenRender(c fiber.Ctx, mutate func(*model.Application) *fiber.Error, render func(fiber.Ctx) error) error {
	if auth.PersistentSecurity(c) && !auth.Revalidate(c) {
		return c.Status(http.StatusUnauthorized).SendString("AUTH_REQUIRED")
	}
	var merr *fiber.Error
	saved := false
	if err := auth.AuthorizedWrite(c, func() error {
		options, err := data.GetAllSettingsOptions()
		if err != nil {
			merr = fiber.NewError(http.StatusInternalServerError, "config error")
			return nil
		}
		if merr = mutate(&options); merr != nil {
			return nil
		}
		saved = data.ReplaceSettings(options)
		return nil
	}); err != nil {
		return err
	}
	if merr != nil {
		return c.Status(merr.Code).SendString(merr.Message)
	}
	if !saved {
		return c.Status(http.StatusInternalServerError).SendString("unable to save settings")
	}
	return render(c)
}

func pageAppearance(c fiber.Ctx) error {
	return renderSettingsPage(c, "Appearance")
}

func pageSettingsHome(c fiber.Ctx) error {
	return renderSettingsPage(c, "Home")
}

func pageSettingsLayout(c fiber.Ctx) error {
	return renderSettingsPage(c, "Layout")
}

func pageSettingsBehavior(c fiber.Ctx) error {
	return renderSettingsPage(c, "Behavior")
}

func pageSettingsIcons(c fiber.Ctx) error {
	return renderSettingsPage(c, "Icons")
}

// settingsPageTitles 页名 -> i18n 键；外壳标题与模板选择共用。
var settingsPageTitles = map[string]string{
	"Appearance": "settings_page_appearance",
	"Home":       "settings_page_home",
	"Layout":     "settings_page_layout",
	"Behavior":   "settings_page_behavior",
	"Icons":      "settings_page_icons",
	"Account":    "settings_page_account",
	"AI":         "settings_page_ai",
	"Others":     "settings_page_others",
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
	if key, ok := settingsPageTitles[pageName]; ok {
		m["SettingsPageTitle"] = i18n.T(options.Locale, key)
	} else {
		m["SettingsPageTitle"] = i18n.T(options.Locale, "app_settings")
	}
	m["PageAppearance"] = define.GetAppBodyStyle()
	m["SettingPages"] = define.SettingPages
	m["SettingsURI"] = define.RegularPages.Settings.Path
	// 主题页并入外观页：明暗模式与强调色所需的模板数据。
	m["AccentColor"] = define.AccentColorCurrent
	m["AccentPresets"] = define.AccentPresets
	customActive := define.AccentColorCurrent != ""
	for _, preset := range define.AccentPresets {
		if define.AccentColorCurrent == preset.Color {
			customActive = false
			break
		}
	}
	m["AccentCustomActive"] = customActive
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
	// 时钟预览/图标联动脚本存在于「首页内容」与「图标」页；其余设置页不含脚本、不带头。
	if (pageName == "Home" || pageName == "Icons") && !define.AppFlags.DisableCSP {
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
	m["OptionTopFrequentCard"] = options.Homepage.ShowTopFrequentCard()
	m["OptionTopRecentCard"] = options.Homepage.ShowTopRecentCard()
	m["OptionTopFrequentWindow"] = frequentWindowString(options.Homepage)
	var hp model.HomepageOptions
	if options.Homepage != nil {
		hp = *options.Homepage
	}
	m["OptionAppOpenMode"] = model.ResolveOpenMode(hp.AppOpenMode, options.OpenAppNewTab)
	m["OptionBookmarkOpenMode"] = model.ResolveOpenMode(hp.BookmarkOpenMode, options.OpenBookmarkNewTab)
	m["OptionMiddleClickMode"] = model.ResolveMiddleClickMode(hp.MiddleClickMode)
	m["OptionDialogLayout"] = data.GetDialogLayout()
	m["OptionNavHoverMenu"] = hp.NavHoverMenu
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

// homepageDraft 读取存量 Homepage 拷贝作为合并底稿。
func homepageDraft() (model.HomepageOptions, error) {
	existing, err := data.GetAllSettingsOptions()
	if err != nil {
		return model.HomepageOptions{}, err
	}
	homepage := model.HomepageOptions{}
	if existing.Homepage != nil {
		homepage = *existing.Homepage
	}
	return homepage, nil
}

// applyTypographyFields 布局微调字段（移动端布局/文字大小/标题大小/隐藏描述），
// 仅应用表单确实携带的项。调用方持有合并底稿。
func applyTypographyFields(c fiber.Ctx, homepage *model.HomepageOptions) *fiber.Error {
	layout, textSize, titleSize, hideDesc := formvalue.Get(c, "mobile-bookmark-layout"), formvalue.Get(c, "navigation-text-size"), formvalue.Get(c, "title-size"), formvalue.Last(c, "hide-app-descriptions")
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
	return nil
}

// applyNavigationFields 导航与行为类 Homepage 字段，presence 门控：
// 表单未携带的字段一律不动存量，供多个拆分页复用同一合并逻辑。
func applyNavigationFields(c fiber.Ctx, homepage *model.HomepageOptions) *fiber.Error {
	mode, columns, bookmarkLayout, navSort := formvalue.Get(c, "category-navigation"), formvalue.Get(c, "desktop-columns"), formvalue.Get(c, "bookmark-layout"), formvalue.Get(c, "nav-sort")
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
	// 统计卡片开关：指针语义（nil=默认开启），checkbox+hidden 成对提交
	// 故表单携带时必为 "0"/"1"；显式 false 以指针形式持久化。
	for _, field := range []struct {
		name string
		slot **bool
	}{
		{"top-frequent-card", &homepage.TopFrequentCard},
		{"top-recent-card", &homepage.TopRecentCard},
	} {
		if !c.Request().PostArgs().Has(field.name) {
			continue
		}
		value := formvalue.Last(c, field.name)
		if value != "0" && value != "1" {
			return fiber.NewError(http.StatusBadRequest, "invalid top card option")
		}
		on := value == "1"
		*field.slot = &on
	}
	// 统计区间：空提交（未携带）不改存量；非法值由 Validate 拒绝。
	if c.Request().PostArgs().Has("top-frequent-window") {
		homepage.TopFrequentWindow = formvalue.Get(c, "top-frequent-window")
	}
	if c.Request().PostArgs().Has("app-open-mode") {
		homepage.AppOpenMode = formvalue.Get(c, "app-open-mode")
	}
	if c.Request().PostArgs().Has("bookmark-open-mode") {
		homepage.BookmarkOpenMode = formvalue.Get(c, "bookmark-open-mode")
	}
	if c.Request().PostArgs().Has("middle-click-mode") {
		homepage.MiddleClickMode = formvalue.Get(c, "middle-click-mode")
	}
	if c.Request().PostArgs().Has("dialog-layout") {
		homepage.DialogLayout = formvalue.Get(c, "dialog-layout")
	}
	// 悬停菜单开关：checkbox+hidden 成对（hidden 在前，formvalue.Last 取末值），
	// 表单携带时必为 "0"/"1"；未携带不动存量。
	if c.Request().PostArgs().Has("nav-hover-menu") {
		homepage.NavHoverMenu = formvalue.Last(c, "nav-hover-menu") == "1"
	}
	if columns != "" {
		if columns == "legacy" {
			homepage.DesktopColumns = ""
		} else {
			homepage.DesktopColumns = columns
		}
	}
	return nil
}

// commitHomepage 校验合并底稿并写回 options。
func commitHomepage(homepage model.HomepageOptions, options *model.Application) *fiber.Error {
	if err := homepage.Validate(); err != nil {
		return fiber.NewError(http.StatusBadRequest, err.Error())
	}
	options.Homepage = &homepage
	return nil
}

// applyClockFields 时钟设置，未携带 clock-timezone-mode 时不动存量。
func applyClockFields(c fiber.Ctx, options *model.Application) *fiber.Error {
	if formvalue.Get(c, "clock-timezone-mode") == "" {
		return nil
	}
	dynamic, seconds := formvalue.Get(c, "clock-dynamic"), formvalue.Last(c, "clock-seconds")
	if (dynamic != "0" && dynamic != "1") || (seconds != "0" && seconds != "1") {
		return fiber.NewError(http.StatusBadRequest, "invalid clock options")
	}
	showSeconds := seconds == "1"
	options.Clock = &model.ClockOptions{Dynamic: dynamic == "1", Seconds: &showSeconds, TimezoneMode: formvalue.Get(c, "clock-timezone-mode"), Timezone: strings.TrimSpace(formvalue.Get(c, "clock-timezone"))}
	if err := clock.Validate(*options.Clock); err != nil {
		return fiber.NewError(http.StatusBadRequest, err.Error())
	}
	return nil
}

// frequentWindowString 把配置的统计区间规范化为模板选项值；
// 未设置或非法存量一律按默认 "30" 展示（与 FrequentWindowDays 读取语义一致）。
func frequentWindowString(homepage *model.HomepageOptions) string {
	switch homepage.FrequentWindowDays() {
	case 7:
		return "7"
	case 90:
		return "90"
	case 0:
		return "all"
	default:
		return "30"
	}
}
