package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"

	yaml "go.yaml.in/yaml/v3"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/define"
	"github.com/modified7827/flare/config/model"
	"github.com/stretchr/testify/require"
)

// 设置拆分数据安全：从「每项均非默认」的配置出发，
// 1) 每页以其渲染表单原样回交 => 配置语义完全一致；
// 2) 每页切换一个字段 => 仅该字段变化。
// 覆盖 checkbox 未勾选 vs 缺省的关键区分。
//
// 初始配置覆盖全部可写字段（访问策略除外——账号页走独立写入通道，
// 其字段已有 reviewfix/access 测试看护）。
const splitTestConfig = `AppVersion: 2.0.0
Title: Split Site
Footer: <i>foot</i>
Header: <b>head</b>
OpenAppNewTab: false
OpenBookmarkNewTab: true
ShowTitle: false
Greetings: aa;bb
ShowSearchComponent: false
DisabledSearchAutoFocus: true
ShowDateTime: true
ShowApps: false
ShowBookmarks: true
HideSettingButton: true
HideVersion: true
HideHelpButton: true
ThemeMode: dark
AccentColor: "#aabbcc"
EnableEncryptedLink: true
IconMode: FILLING
IconRefreshDays: 30
IconRetryHours: 12
Locale: en
Homepage:
  BookmarkLayout: sections
  DesktopColumns: "6"
  CategoryNavigation: tabs
  MobileBookmarkLayout: compact
  NavSort: clicks
  NavigationTextSize: large
  TitleSize: prominent
  HideAppDescriptions: true
  TopFrequentCard: false
  TopRecentCard: false
  TopFrequentWindow: "90"
  NavHoverMenu: true
  AppOpenMode: current
  BookmarkOpenMode: new
  MiddleClickMode: new
  DialogLayout: mac
Clock:
  Dynamic: true
  Seconds: true
  TimezoneMode: custom
  Timezone: Asia/Shanghai
`

func splitRouter(t *testing.T) http.Handler {
	t.Helper()
	original := define.AppFlags
	t.Cleanup(func() { define.AppFlags = original })
	require.NoError(t, os.WriteFile("config.yml", []byte(splitTestConfig), 0600))
	handler, err := NewRouter(&model.Flags{Port: 5005, DisableLoginMode: true, EnableOfflineMode: true})
	require.NoError(t, err)
	return handler
}

func splitPost(t *testing.T, serve http.Handler, path string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	serve.ServeHTTP(rec, req)
	require.Equal(t, 200, rec.Code, "POST %s body=%s", path, rec.Body.String()[:min(200, len(rec.Body.String()))])
	return rec
}

func splitReadConfig(t *testing.T) model.Application {
	t.Helper()
	raw, err := os.ReadFile("config.yml")
	require.NoError(t, err)
	var app model.Application
	require.NoError(t, yaml.Unmarshal(raw, &app))
	return app
}

// splitForms 每页「按当前配置原样渲染」的表单值。布尔开关均为 checkbox+hidden
// 成对语义：开=首值 1、关=首值 0——与初始配置一一对应。
func splitForms() map[string]url.Values {
	return map[string]url.Values{
		"/settings/appearance": {
			"locale":               {"en"},
			"navigation-text-size": {"large"},
			"title-size":           {"prominent"},
		},
		"/settings/home": {
			"title":               {"Split Site"},
			"header":              {"<b>head</b>"},
			"footer":              {"<i>foot</i>"},
			"greetings":           {"aa;bb"},
			"show-title":          {"0"},
			"show-datetime":       {"0", "1"},
			"show-apps":           {"0"},
			"show-bookmarks":      {"0", "1"},
			"hide-version":        {"0", "1"},
			"top-frequent-card":   {"0"},
			"top-recent-card":     {"0"},
			"top-frequent-window": {"90"},
			"clock-dynamic":       {"1"},
			"clock-seconds":       {"0", "1"},
			"clock-timezone-mode": {"custom"},
			"clock-timezone":      {"Asia/Shanghai"},
		},
		"/settings/layout": {
			"bookmark-layout":        {"sections"},
			"category-navigation":    {"tabs"},
			"default-category":       {""},
			"nav-sort":               {"clicks"},
			"desktop-columns":        {"6"},
			"mobile-bookmark-layout": {"compact"},
			"hide-app-descriptions":  {"0", "1"},
		},
		"/settings/behavior": {
			"app-open-mode":          {"current"},
			"bookmark-open-mode":     {"new"},
			"middle-click-mode":      {"new"},
			"dialog-layout":          {"mac"},
			"nav-hover-menu":         {"0", "1"},
			"show-search-component":  {"0"},
			"search-auto-focus":      {"0"},
			"hide-settings-button":   {"0", "1"},
			"hide-help-button":       {"0", "1"},
		},
		"/settings/icons": {
			"icon-mode":         {"FILLING"},
			"icon-refresh-days": {"30"},
			"icon-retry-hours":  {"12"},
		},
	}
}

// TestSettingsSplitRoundTripNoop 每页原样回交后配置语义必须完全一致。
func TestSettingsSplitRoundTripNoop(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("FLARE_BASELINE", "1")
	serve := splitRouter(t)
	baseline := splitReadConfig(t)
	for path, form := range splitForms() {
		splitPost(t, serve, path, form)
		got := splitReadConfig(t)
		require.True(t, reflect.DeepEqual(baseline, got), "POST %s changed config:\nbefore=%+v\nafter=%+v", path, baseline.Homepage, got.Homepage)
	}
}

// TestSettingsSplitToggleIsolated 每页切换一个字段，其余字段不得变化。
func TestSettingsSplitToggleIsolated(t *testing.T) {
	cases := []struct {
		name   string
		path   string
		mutate func(url.Values)
		check  func(t *testing.T, before, after model.Application)
	}{
		{
			name: "appearance-title-size",
			path: "/settings/appearance",
			mutate: func(v url.Values) { v.Set("title-size", "compact") },
			check: func(t *testing.T, before, after model.Application) {
				require.Equal(t, "compact", after.Homepage.TitleSize)
			},
		},
		{
			name: "home-hide-version-off",
			path: "/settings/home",
			mutate: func(v url.Values) { v["hide-version"] = []string{"0"} },
			check: func(t *testing.T, before, after model.Application) {
				require.False(t, after.HideVersion)
			},
		},
		{
			name: "layout-navsort",
			path: "/settings/layout",
			mutate: func(v url.Values) { v.Set("nav-sort", "recent") },
			check: func(t *testing.T, before, after model.Application) {
				require.Equal(t, "recent", after.Homepage.NavSort)
			},
		},
		{
			name: "behavior-dialog-layout",
			path: "/settings/behavior",
			mutate: func(v url.Values) { v.Set("dialog-layout", "win") },
			check: func(t *testing.T, before, after model.Application) {
				require.Equal(t, "win", after.Homepage.DialogLayout)
			},
		},
		{
			name: "icons-refresh-days",
			path: "/settings/icons",
			mutate: func(v url.Values) { v.Set("icon-refresh-days", "7") },
			check: func(t *testing.T, before, after model.Application) {
				require.Equal(t, 7, after.IconRefreshDays)
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			t.Setenv("FLARE_BASELINE", "1")
			serve := splitRouter(t)
			before := splitReadConfig(t)
			form := splitForms()[tc.path]
			tc.mutate(form)
			splitPost(t, serve, tc.path, form)
			after := splitReadConfig(t)
			tc.check(t, before, after)
			// 除被切换字段外完全一致：把变化字段回置后做整体 DeepEqual。
			normalizeForIsolation(tc.path, &before, &after)
			require.True(t, reflect.DeepEqual(before, after), "config drift beyond toggled field:\nbefore=%+v\nafter=%+v", before, after)
		})
	}
}

// normalizeForIsolation 把各用例被切换的字段在两侧对齐，便于整体比较其余字段。
func normalizeForIsolation(path string, before, after *model.Application) {
	switch path {
	case "/settings/appearance":
		before.Homepage.TitleSize = after.Homepage.TitleSize
	case "/settings/home":
		before.HideVersion = after.HideVersion
	case "/settings/layout":
		before.Homepage.NavSort = after.Homepage.NavSort
	case "/settings/behavior":
		before.Homepage.DialogLayout = after.Homepage.DialogLayout
	case "/settings/icons":
		before.IconRefreshDays = after.IconRefreshDays
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// splitSwitch 描述一个 checkbox 开关的读写语义。
type splitSwitch struct {
	page  string // 所属设置页
	field string // 表单字段名
	// get 从配置读取开关状态；set 归一化两侧差异用于隔离比较。
	get func(app *model.Application) bool
	set func(app *model.Application, on bool)
}

func splitSwitches() []splitSwitch {
	home := func(app *model.Application) *model.HomepageOptions {
		if app.Homepage == nil {
			app.Homepage = &model.HomepageOptions{}
		}
		return app.Homepage
	}
	ptrBool := func(p **bool) func(bool) {
		return func(v bool) { *p = &v }
	}
	_ = ptrBool
	return []splitSwitch{
		{"/settings/home", "show-title", func(a *model.Application) bool { return a.ShowTitle }, func(a *model.Application, v bool) { a.ShowTitle = v }},
		{"/settings/home", "show-datetime", func(a *model.Application) bool { return a.ShowDateTime }, func(a *model.Application, v bool) { a.ShowDateTime = v }},
		{"/settings/home", "show-apps", func(a *model.Application) bool { return a.ShowApps }, func(a *model.Application, v bool) { a.ShowApps = v }},
		{"/settings/home", "show-bookmarks", func(a *model.Application) bool { return a.ShowBookmarks }, func(a *model.Application, v bool) { a.ShowBookmarks = v }},
		{"/settings/home", "hide-version", func(a *model.Application) bool { return a.HideVersion }, func(a *model.Application, v bool) { a.HideVersion = v }},
		{"/settings/home", "top-frequent-card", func(a *model.Application) bool { return a.Homepage != nil && a.Homepage.TopFrequentCard != nil && *a.Homepage.TopFrequentCard }, func(a *model.Application, v bool) { home(a).TopFrequentCard = &v }},
		{"/settings/home", "top-recent-card", func(a *model.Application) bool { return a.Homepage != nil && a.Homepage.TopRecentCard != nil && *a.Homepage.TopRecentCard }, func(a *model.Application, v bool) { home(a).TopRecentCard = &v }},
		{"/settings/home", "clock-seconds", func(a *model.Application) bool { return a.Clock != nil && a.Clock.Seconds != nil && *a.Clock.Seconds }, func(a *model.Application, v bool) {
			if a.Clock == nil {
				a.Clock = &model.ClockOptions{}
			}
			a.Clock.Seconds = &v
		}},
		{"/settings/layout", "hide-app-descriptions", func(a *model.Application) bool { return a.Homepage != nil && a.Homepage.HideAppDescriptions }, func(a *model.Application, v bool) { home(a).HideAppDescriptions = v }},
		{"/settings/behavior", "nav-hover-menu", func(a *model.Application) bool { return a.Homepage != nil && a.Homepage.NavHoverMenu }, func(a *model.Application, v bool) { home(a).NavHoverMenu = v }},
		{"/settings/behavior", "show-search-component", func(a *model.Application) bool { return a.ShowSearchComponent }, func(a *model.Application, v bool) { a.ShowSearchComponent = v }},
		{"/settings/behavior", "search-auto-focus", func(a *model.Application) bool { return !a.DisabledSearchAutoFocus }, func(a *model.Application, v bool) { a.DisabledSearchAutoFocus = !v }},
		{"/settings/behavior", "hide-settings-button", func(a *model.Application) bool { return a.HideSettingsButton }, func(a *model.Application, v bool) { a.HideSettingsButton = v }},
		{"/settings/behavior", "hide-help-button", func(a *model.Application) bool { return a.HideHelpButton }, func(a *model.Application, v bool) { a.HideHelpButton = v }},
		{"/settings/icons", "icon-mode", func(a *model.Application) bool { return a.IconMode == "FILLING" }, func(a *model.Application, v bool) {
			if v {
				a.IconMode = "FILLING"
			} else {
				a.IconMode = "DEFAULT"
			}
		}},
	}
}

// splitEncodeSwitch 按浏览器 checkbox+hidden（hidden 在前）DOM 序编码开关状态；
// icon-mode 无 hidden 配对，关闭时整个字段缺省。
func splitEncodeSwitch(form url.Values, field string, on bool) {
	if field == "icon-mode" {
		if on {
			form[field] = []string{"FILLING"}
		} else {
			delete(form, field)
		}
		return
	}
	if on {
		form[field] = []string{"0", "1"}
	} else {
		form[field] = []string{"0"}
	}
}

// TestSettingsSplitSwitchBothDirections 每个开关都必须双向可切：
// 连发 on/off/on 三次整页表单，无论初始态如何都覆盖 off→on 与 on→off，
// 且每次除目标字段外配置语义完全不变。
func TestSettingsSplitSwitchBothDirections(t *testing.T) {
	for _, sw := range splitSwitches() {
		t.Run(sw.page+"/"+sw.field, func(t *testing.T) {
			t.Chdir(t.TempDir())
			t.Setenv("FLARE_BASELINE", "1")
			serve := splitRouter(t)
			base := splitForms()[sw.page]
			var previous model.Application
			for step, on := range []bool{true, false, true} {
				form := url.Values{}
				for key, values := range base {
					form[key] = append([]string(nil), values...)
				}
				splitEncodeSwitch(form, sw.field, on)
				splitPost(t, serve, sw.page, form)
				got := splitReadConfig(t)
				require.Equal(t, on, sw.get(&got), "step %d field %s", step, sw.field)
				// 隔离性：与上一次结果比较时仅允许目标字段差异。
				if step > 0 {
					want := previous
					sw.set(&want, on)
					require.True(t, reflect.DeepEqual(want, got), "drift beyond %s at step %d:\nwant=%+v\ngot=%+v", sw.field, step, want, got)
				}
				previous = got
			}
		})
	}
}

// TestSettingsSplitRedirects 旧入口重定向契约。
func TestSettingsSplitRedirects(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("FLARE_BASELINE", "1")
	serve := splitRouter(t)
	for path, target := range map[string]string{
		"/settings":          "/features",
		"/settings/theme":    "/settings/appearance",
		"/settings/advanced": "/settings/layout",
	} {
		rec := httptest.NewRecorder()
		serve.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		require.Equal(t, http.StatusFound, rec.Code, path)
		require.Equal(t, target, rec.Header().Get("Location"), path)
	}
	// 旧 POST 端点已移除：/settings/theme 不再有 POST 处理器。
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/settings/theme", strings.NewReader("theme_mode=dark"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	serve.ServeHTTP(rec, req)
	require.NotEqual(t, 200, rec.Code, "legacy POST must not be served")
	// 主题模式写已并入外观页 POST。
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/settings/appearance", strings.NewReader("theme_mode=light"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	serve.ServeHTTP(rec, req)
	require.Equal(t, 200, rec.Code)
	options, err := data.GetAllSettingsOptions()
	require.NoError(t, err)
	require.Equal(t, "light", options.ThemeMode)
}
