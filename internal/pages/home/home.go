package home

import (
	"crypto/tls"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/define"
	"github.com/modified7827/flare/config/model"
	"github.com/modified7827/flare/internal/auth"
	"github.com/modified7827/flare/internal/clock"
	"github.com/modified7827/flare/internal/fn"
	"github.com/modified7827/flare/internal/i18n"
	"github.com/modified7827/flare/internal/pool"
)

const _cspValue = "script-src 'none'; object-src 'none'; base-uri 'none'; require-trusted-types-for 'script'; report-uri 'none';"

func setCSPHeader(c fiber.Ctx) {
	if !define.AppFlags.DisableCSP {
		c.Set("Content-Security-Policy", _cspValue)
	}
}

// pageBodyStyle 在主题 CSS 变量基础上叠加自定义背景图。
// 背景值写入前已经过 data.ValidBackgroundValue 校验，渲染侧再做一次防御性检查。
func pageBodyStyle(options model.Application) template.CSS {
	base := define.GetAppBodyStyle()
	bg := strings.TrimSpace(options.BackgroundImage)
	if bg == "" || !data.ValidBackgroundValue(bg) {
		return base
	}
	return base + template.CSS(";background-image:url("+bg+");background-size:cover;background-position:center;background-attachment:fixed")
}

func RegisterRouting(e *fiber.App) {
	if define.AppFlags.Visibility != "PRIVATE" {
		e.Get(define.RegularPages.Home.Path, pageHome)
		e.Get(define.RegularPages.Features.Path, renderFeatures)
		e.Get(define.RegularPages.Help.Path, redirectToFeatures)
		e.Get(define.RegularPages.Applications.Path, pageApplication)
		e.Get(define.RegularPages.Bookmarks.Path, pageBookmark)
	} else {
		e.Get(define.RegularPages.Home.Path, auth.AuthRequired, pageHome)
		e.Get(define.RegularPages.Features.Path, auth.AuthRequired, renderFeatures)
		e.Get(define.RegularPages.Help.Path, auth.AuthRequired, redirectToFeatures)
		e.Get(define.RegularPages.Applications.Path, auth.AuthRequired, pageApplication)
		e.Get(define.RegularPages.Bookmarks.Path, auth.AuthRequired, pageBookmark)
	}
	e.Get("/navigation/csrf", auth.AuthRequired, navigationCSRF)
	e.Get("/navigation/hit", auth.AuthRequired, recordNavHit)
	e.Post("/navigation/reorder", auth.AuthRequired, reorderNavigation)
	e.Post("/navigation/delete", auth.AuthRequired, deleteNavigationItem)
	e.Post("/navigation/categories/reorder", auth.AuthRequired, reorderCategories)
	e.Post("/navigation/add", auth.AuthRequired, addNavigationItem)
	e.Post("/navigation/private", auth.AuthRequired, togglePrivate)
}

func pageHome(c fiber.Ctx) error {
	return render(c, strings.TrimSpace(c.Query("search")))
}

// redirectToFeatures 兼容旧版 /help 书签，永久跳转到功能菜单。
func redirectToFeatures(c fiber.Ctx) error {
	return c.Redirect().Status(http.StatusMovedPermanently).To(define.RegularPages.Features.Path)
}

func renderFeatures(c fiber.Ctx) error {
	options, err := requestSettings(c)
	if err != nil {
		return c.Status(http.StatusInternalServerError).SendString("config error")
	}
	locale := options.Locale
	if locale == "" {
		locale = "zh"
	}
	setCSPHeader(c)
	m := pool.GetTemplateMap()
	defer pool.PutTemplateMap(m)
	m["Locale"] = locale
	m["PageName"] = "Home"
	m["PageAppearance"] = pageBodyStyle(options)
	m["SettingPages"] = define.SettingPages
	m["DebugMode"] = define.AppFlags.DebugMode
	m["PageInlineStyle"] = define.GetPageInlineStyle()
	m["ThemeMode"] = define.GetThemeMode()
	// 帮助页同样遵循全站统一的返回首页规范：头部左侧、标题之前
	m["SubPage"] = true
	m["PageName"] = i18n.T(locale, "page_features")
	m["BookmarksURI"] = define.RegularPages.Bookmarks.Path
	m["ApplicationsURI"] = define.RegularPages.Applications.Path
	m["SettingsURI"] = define.RegularPages.Settings.Path
	m["Applications"] = GenerateFeaturesTemplate()
	m["SearchKeyword"] = template.HTML(i18n.T(locale, "search_placeholder"))
	m["HasKeyword"] = false
	// 帮助页只有十余张静态快捷卡片，书签搜索框在此没有实际用途，不下发组件与脚本。
	m["ShowSearchComponent"] = false
	m["DisabledSearchAutoFocus"] = true
	m["OptionTitle"] = options.Title
	m["OptionFooter"] = template.HTML(options.Footer)
	m["OptionHeader"] = template.HTML(options.Header)
	m["OptionOpenAppNewTab"] = options.OpenAppNewTab
	m["OptionOpenBookmarkNewTab"] = options.OpenBookmarkNewTab
	m["OptionShowTitle"] = options.ShowTitle
	m["OptionShowDateTime"] = options.ShowDateTime
	m["OptionShowApps"] = true
	m["OptionShowBookmarks"] = false
	m["OptionHideSettingsButton"] = options.HideSettingsButton
	m["EditorEnabled"] = define.AppFlags.EnableEditor
	m["OptionHideHelpButton"] = options.HideHelpButton
	return renderClockPage(c, m, options, true)
}

func pageBookmark(c fiber.Ctx) error {
	if selected := c.Query("category"); selected != "" && !requestReadableCategory(c, selected, auth.CheckUserIsLogin(c)) {
		return fiber.ErrNotFound
	}
	setCSPHeader(c)
	options, err := requestSettings(c)
	if err != nil {
		return c.Status(http.StatusInternalServerError).SendString("config error")
	}
	locale := options.Locale
	if locale == "" {
		locale = "zh"
	}
	requestURL := parseRequestURL(c)
	m := pool.GetTemplateMap()
	defer pool.PutTemplateMap(m)
	m["Locale"] = locale
	m["DebugMode"] = define.AppFlags.DebugMode
	m["PageInlineStyle"] = define.GetPageInlineStyle()
	m["ThemeMode"] = define.GetThemeMode()
	m["PageName"] = i18n.T(locale, "page_bookmarks")
	m["SubPage"] = true
	m["PageAppearance"] = pageBodyStyle(options)
	m["BodyClassName"] = homepageBodyClasses(options)
	m["SettingPages"] = define.SettingPages
	m["BookmarksURI"] = define.RegularPages.Bookmarks.Path
	m["ApplicationsURI"] = define.RegularPages.Applications.Path
	m["SettingsURI"] = define.RegularPages.Settings.Path
	if options.ShowBookmarks {
		m["Bookmarks"], m["BookmarksError"] = generateBookmarkNavigationForRead(strings.TrimSpace(c.Query("search")), resolveSelectedCategory(c, &options, strings.TrimSpace(c.Query("search"))), c.Path(), &options, auth.CheckUserIsLogin(c), auth.BufferedReadTentative(c), &requestURL)
		if auth.BufferedReadTentative(c) && m["BookmarksError"] != "" {
			return c.Status(http.StatusInternalServerError).SendString("navigation unavailable")
		}
	}
	m["OptionTitle"] = options.Title
	m["OptionOpenBookmarkNewTab"] = options.OpenBookmarkNewTab
	m["OptionShowBookmarks"] = options.ShowBookmarks
	m["OptionHideSettingsButton"] = options.HideSettingsButton
	m["EditorEnabled"] = define.AppFlags.EnableEditor
	m["OptionHideHelpButton"] = options.HideHelpButton
	return c.Status(http.StatusOK).Render("home.html", m)
}

func pageApplication(c fiber.Ctx) error {
	options, err := requestSettings(c)
	if err != nil {
		return c.Status(http.StatusInternalServerError).SendString("config error")
	}
	locale := options.Locale
	if locale == "" {
		locale = "zh"
	}
	requestURL := parseRequestURL(c)
	m := pool.GetTemplateMap()
	defer pool.PutTemplateMap(m)
	m["Locale"] = locale
	m["DebugMode"] = define.AppFlags.DebugMode
	m["PageInlineStyle"] = define.GetPageInlineStyle()
	m["ThemeMode"] = define.GetThemeMode()
	m["BookmarksURI"] = define.RegularPages.Bookmarks.Path
	m["ApplicationsURI"] = define.RegularPages.Applications.Path
	m["SettingsURI"] = define.RegularPages.Settings.Path
	if options.ShowApps {
		m["Applications"], m["ApplicationsError"] = generateApplicationsForRead("", &options, auth.CheckUserIsLogin(c), auth.BufferedReadTentative(c), &requestURL)
		if auth.BufferedReadTentative(c) && m["ApplicationsError"] != "" {
			return c.Status(http.StatusInternalServerError).SendString("navigation unavailable")
		}
	}
	m["PageName"] = i18n.T(locale, "page_apps")
	m["SubPage"] = true
	m["PageAppearance"] = pageBodyStyle(options)
	m["BodyClassName"] = homepageBodyClasses(options)
	m["OptionTitle"] = options.Title
	m["OptionOpenAppNewTab"] = options.OpenAppNewTab
	m["OptionShowApps"] = options.ShowApps
	m["OptionHideSettingsButton"] = options.HideSettingsButton
	m["EditorEnabled"] = define.AppFlags.EnableEditor
	m["OptionHideHelpButton"] = options.HideHelpButton
	return c.Status(http.StatusOK).Render("home.html", m)
}


// resolveSelectedCategory：tabs 导航模式配置了默认分类时，
// 无任何查询参数的落地访问落到默认分类；显式 ?category=（含空值=全部）
// 或带搜索词的请求一律尊重原始参数。
func resolveSelectedCategory(c fiber.Ctx, options *model.Application, filter string) string {
	selected := c.Query("category")
	if options.Homepage == nil || options.Homepage.CategoryNavigation != "tabs" || options.Homepage.DefaultCategory == "" {
		return selected
	}
	if !c.Request().URI().QueryArgs().Has("category") && filter == "" {
		return options.Homepage.DefaultCategory
	}
	return selected
}

func render(c fiber.Ctx, filter string) error {
	requested := c.Query("category")
	if requested != "" && !requestReadableCategory(c, requested, auth.CheckUserIsLogin(c)) {
		return fiber.ErrNotFound
	}
	options, err := requestSettings(c)
	if err != nil {
		return c.Status(http.StatusInternalServerError).SendString("config error")
	}
	administrator := auth.CheckUserIsLogin(c)
	appsView, bookmarksView, viewErr := data.LoadNavigationViews(options.ShowApps, options.ShowBookmarks, administrator, auth.BufferedReadTentative(c))
	if auth.BufferedReadTentative(c) && viewErr != nil {
		return c.Status(http.StatusInternalServerError).SendString("navigation unavailable")
	}
	requestURL := parseRequestURL(c)
	locale := options.Locale
	if locale == "" {
		locale = "zh"
	}
	hasKeyword := false
	searchKeyword := i18n.T(locale, "search_placeholder")
	if filter != "" {
		searchKeyword = i18n.Tf(locale, "search_result", filter)
		hasKeyword = true
	}
	setCSPHeader(c)
	m := pool.GetTemplateMap()
	defer pool.PutTemplateMap(m)
	m["Locale"] = locale
	m["PageName"] = "Home"
	m["PageAppearance"] = pageBodyStyle(options)
	m["SettingPages"] = define.SettingPages
	m["DebugMode"] = define.AppFlags.DebugMode
	m["PageInlineStyle"] = define.GetPageInlineStyle()
	m["ThemeMode"] = define.GetThemeMode()
	m["BookmarksURI"] = define.RegularPages.Bookmarks.Path
	m["ApplicationsURI"] = define.RegularPages.Applications.Path
	m["SettingsURI"] = define.RegularPages.Settings.Path
	var apps template.HTML
	if options.ShowApps {
		if viewErr != nil {
			m["ApplicationsError"] = navigationDataError("applications", options.Locale, viewErr)
		} else {
			apps = navigationFragment(appsView, &options, true, filter, "", c.Path(), &requestURL)
		}
	}
	selected := resolveSelectedCategory(c, &options, filter)
	m["BookmarkCategory"] = selected
	var bookmarks template.HTML
	if options.ShowBookmarks {
		if viewErr != nil {
			m["BookmarksError"] = navigationDataError("bookmarks", options.Locale, viewErr)
		} else {
			bookmarks = navigationFragment(bookmarksView, &options, false, filter, selected, c.Path(), &requestURL)
		}
	}
	m["Applications"] = apps
	m["Bookmarks"] = bookmarks
	if filter != "" {
		m["SearchNoResults"] = searchHasNoResults(m, options, apps, bookmarks)
	}
	m["SearchKeyword"] = searchKeyword
	m["SearchQuery"] = filter
	m["HasKeyword"] = hasKeyword
	m["ShowSearchComponent"] = options.ShowSearchComponent
	// Keep the script-free homepage while avoiding an unsolicited mobile keyboard.
	ua := strings.ToLower(c.Get("User-Agent"))
	mobile := isMobileUserAgent(ua)
	c.Response().Header.Add("Vary", "User-Agent")
	m["DisabledSearchAutoFocus"] = options.DisabledSearchAutoFocus || mobile
	m["OptionTitle"] = options.Title
	m["OptionFooter"] = template.HTML(options.Footer)
	m["OptionHeader"] = template.HTML(options.Header)
	m["OptionOpenAppNewTab"] = options.OpenAppNewTab
	m["OptionOpenBookmarkNewTab"] = options.OpenBookmarkNewTab
	m["OptionShowTitle"] = options.ShowTitle
	m["OptionShowDateTime"] = options.ShowDateTime
	m["OptionShowApps"] = options.ShowApps
	m["OptionShowBookmarks"] = options.ShowBookmarks
	m["OptionHideSettingsButton"] = options.HideSettingsButton
	m["EditorEnabled"] = define.AppFlags.EnableEditor
	m["OptionHideHelpButton"] = options.HideHelpButton
	m["BodyClassName"] = homepageBodyClasses(options)
	m["NavAdmin"] = administrator
	// 最常访问排序需要全访客点击上报脚本；手动/最近添加无需注入。
	m["NavTrack"] = options.Homepage != nil && options.Homepage.NavSort == "clicks"
	return renderClockPage(c, m, options, true)
}

func renderClockPage(c fiber.Ctx, m map[string]any, options model.Application, greeting bool) error {
	if options.Locale == "" {
		options.Locale = "zh"
	}
	resolved := clock.Populate(m, options, time.Now(), greeting)
	applyHomeScriptPolicy(c, resolved.Enhance, m["ShowSearchComponent"] == true, m["NavAdmin"] == true, m["NavTrack"] == true)
	return c.Status(http.StatusOK).Render("home.html", m)
}

// parseRequestURL preserves the dynamic bookmark URL metadata without adapting the handler.
func parseRequestURL(c fiber.Ctx) fn.DynamicURL {
	path := url.URL{Path: c.Path()}
	r := http.Request{Host: string(c.Request().Host()), URL: &path, RequestURI: c.OriginalURL()}
	if c.RequestCtx().IsTLS() {
		r.TLS = &tls.ConnectionState{}
	}
	return fn.ParseRequestURLTo(&r)
}

// homepageBodyClasses keeps appearance preferences consistent on navigation pages.
func homepageBodyClasses(options model.Application) string {
	return options.Homepage.Classes()
}

func searchHasNoResults(m map[string]any, options model.Application, apps, bookmarks template.HTML) bool {
	dataFailed := m["ApplicationsError"] != nil && m["ApplicationsError"] != "" || m["BookmarksError"] != nil && m["BookmarksError"] != ""
	return !dataFailed && (!options.ShowApps || !strings.Contains(string(apps), `class="app-item"`)) && (!options.ShowBookmarks || !strings.Contains(string(bookmarks), `class="bookmark"`))
}

func isMobileUserAgent(ua string) bool {
	return strings.Contains(ua, "mobile") || strings.Contains(ua, "android") || strings.Contains(ua, "ipad") || strings.Contains(ua, "iphone")
}

func readableCategory(id string, administrator bool) bool {
	readable, err := data.ReadableBookmarkCategory(id, administrator)
	return err == nil && readable
}
