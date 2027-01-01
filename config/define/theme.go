package define

// TODO：挪到合适地方，拆分 assets

import (
	"html/template"
	"strings"
	"sync"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/model"
)

// 程序运行默认使用内置的主题配色
var themeMu sync.RWMutex
var themeGeneration uint64

var ThemePalettes = getDefaultThemePalettes()
var ThemeCurrent = ""
var ThemePrimaryColor = ""

// ThemeModeCurrent 界面明暗模式：auto（跟随系统，默认）/ dark / light。
var ThemeModeCurrent = "auto"

// AccentColorCurrent 自定义强调色（#rrggbb 小写），空串表示内置默认色。
var AccentColorCurrent = ""

// DialogLayoutCurrent 弹窗按钮布局：win（确定在左，默认）/ mac（确定在右）。
var DialogLayoutCurrent = "win"

func GetThemeMode() string {
	themeMu.RLock()
	defer themeMu.RUnlock()
	return ThemeModeCurrent
}

func Init() {
	initPageInlineStyle()
	UpdatePagePalettes()
	initPagePrimaryColorCache()
}

// 页面内缓存
var _CACHE_PAGE_INLINE_STYLE template.CSS

// 用于mdi
var CACHE_APP_CURRENT_THEME_PRIMARY_COLOR string

func GetPageInlineStyle() template.CSS {
	return _CACHE_PAGE_INLINE_STYLE
}

func initPageInlineStyle() {
	if AppFlags.DebugMode {
		return
	}

	_CACHE_PAGE_INLINE_STYLE = template.CSS(PAGE_INLINE_STYLE)
}

func initPagePrimaryColorCache() {
	SetTheme(data.GetThemeName())
}

// 页面 body cssvar 样式
var _CACHE_PAGE_BODY_THEME_NAME template.CSS

func GetAppBodyStyle() template.CSS {
	themeMu.RLock()
	defer themeMu.RUnlock()
	return _CACHE_PAGE_BODY_THEME_NAME
}

// ThemeSnapshot returns a consistent theme name/color pair for one resource.
func ThemeSnapshot() (string, string) {
	themeMu.RLock()
	defer themeMu.RUnlock()
	return ThemeCurrent, ThemePrimaryColor
}

// ThemeRenderSnapshot also detects an ABA theme change during HTML generation.
func ThemeRenderSnapshot() (string, string, uint64) {
	themeMu.RLock()
	defer themeMu.RUnlock()
	return ThemeCurrent, ThemePrimaryColor, themeGeneration
}

func IsKnownTheme(theme string) bool {
	for _, item := range ThemePalettes {
		if item.Name == theme {
			return true
		}
	}
	return false
}

func GetThemePrimaryColor(theme string) string {
	for _, item := range ThemePalettes {
		if item.Name == theme {
			return item.Colors.Primary
		}
	}
	return ThemePalettes[0].Colors.Primary
}

const emptyPageBodyStyle = template.CSS(``)

// SetTheme publishes the body style and icon colors together, after persistence.
func SetTheme(theme string) {
	themeMu.Lock()
	defer themeMu.Unlock()
	themeGeneration++
	ThemeCurrent = theme
	ThemePrimaryColor = GetThemePrimaryColor(theme)
	CACHE_APP_CURRENT_THEME_PRIMARY_COLOR = ThemePrimaryColor
	// 页面基底与强调色由 ThemeMode（data-theme + prefers-color-scheme）驱动；
	// 调色板仅继续影响 MDI 图标取色（ThemePrimaryColor），不再下发页面配色。
	_CACHE_PAGE_BODY_THEME_NAME = buildBodyStyleLocked()
}

// AccentPreset 强调色预设：Name 为 i18n 键，Color 兼顾明暗两种模式的可读性。
type AccentPreset struct {
	Name    string
	Color   string
	Default bool
}

// AccentPresets 最佳实践预设，均可加白字且在深/浅底色上清晰。
var AccentPresets = []AccentPreset{
	{Name: "accent_blue", Color: "#007aff"},
	{Name: "accent_green", Color: "#10a37f", Default: true},
	{Name: "accent_orange", Color: "#e8590c"},
	{Name: "accent_red", Color: "#e5484d"},
	{Name: "accent_purple", Color: "#8e4ec6"},
	{Name: "accent_teal", Color: "#12a594"},
}

// NormalizeAccentColor 校验并归一化 #rrggbb（小写）；非法输入返回空串。
func NormalizeAccentColor(color string) string {
	c := strings.ToLower(strings.TrimSpace(color))
	if len(c) == 4 && c[0] == '#' { // #rgb 展开为 #rrggbb
		c = "#" + string(c[1]) + string(c[1]) + string(c[2]) + string(c[2]) + string(c[3]) + string(c[3])
	}
	if len(c) != 7 || c[0] != '#' {
		return ""
	}
	for _, r := range c[1:] {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return ""
		}
	}
	return c
}

// SetAccentColor 发布自定义强调色；空串恢复内置默认。需在持久化成功后调用。
func SetAccentColor(color string) {
	themeMu.Lock()
	defer themeMu.Unlock()
	themeGeneration++
	AccentColorCurrent = NormalizeAccentColor(color)
	_CACHE_PAGE_BODY_THEME_NAME = buildBodyStyleLocked()
}

// buildBodyStyleLocked 生成 body 内联 CSS 变量覆盖。调用方须已持有 themeMu。
// 通过 body 内联自定义属性覆盖 :root 令牌（继承链上 body 更近），
// 令牌已统一到 ui 系命名（--accent-color / --accent-soft-color）。
func buildBodyStyleLocked() template.CSS {
	style := ""
	if AccentColorCurrent != "" {
		c := AccentColorCurrent
		style += "--accent-color:" + c + ";--accent-soft-color:color-mix(in srgb, " + c + " 14%, transparent);"
	}
	// 弹窗按钮布局：win = 确定类按钮视觉居左（DOM 顺序统一为取消在前，
	// 与 mac 一致），mac 无需重排（order 0）。
	if DialogLayoutCurrent != "mac" {
		style += "--dialog-confirm-order:-1;"
	}
	if style == "" {
		return emptyPageBodyStyle
	}
	return template.CSS(strings.TrimSuffix(style, ";"))
}

func UpdatePagePalettes() {
	SetTheme(data.GetThemeName())
	SetThemeMode(data.GetThemeMode())
	SetAccentColor(data.GetAccentColor())
	SetDialogLayout(data.GetDialogLayout())
}

// SetDialogLayout 发布弹窗按钮布局；非法值回退 win。需在持久化成功后调用。
func SetDialogLayout(layout string) {
	switch layout {
	case "mac":
	default:
		layout = "win"
	}
	themeMu.Lock()
	defer themeMu.Unlock()
	themeGeneration++
	DialogLayoutCurrent = layout
	_CACHE_PAGE_BODY_THEME_NAME = buildBodyStyleLocked()
}

// SetThemeMode 发布明暗模式，非法值回退 auto。
func SetThemeMode(mode string) {
	switch mode {
	case "dark", "light":
	default:
		mode = "auto"
	}
	themeMu.Lock()
	defer themeMu.Unlock()
	ThemeModeCurrent = mode
}

func getDefaultThemePalettes() []model.Theme {
	return []model.Theme{
		{
			Name:   "blackboard",
			Colors: model.Palette{Background: "#1a1a1a", Primary: "#FFFDEA", Accent: "#5c5c5c"},
		},
		{
			Name:   "gazette",
			Colors: model.Palette{Background: "#F2F7FF", Primary: "#000000", Accent: "#5c5c5c"},
		},
		{
			Name:   "espresso",
			Colors: model.Palette{Background: "#21211F", Primary: "#D1B59A", Accent: "#4E4E4E"},
		},
		{
			Name:   "cab",
			Colors: model.Palette{Background: "#F6D305", Primary: "#1F1F1F", Accent: "#424242"},
		},
		{
			Name:   "cloud",
			Colors: model.Palette{Background: "#f1f2f0", Primary: "#35342f", Accent: "#37bbe4"},
		},
		{
			Name:   "lime",
			Colors: model.Palette{Background: "#263238", Primary: "#AABBC3", Accent: "#aeea00"},
		},
		{
			Name:   "white",
			Colors: model.Palette{Background: "#ffffff", Primary: "#222222", Accent: "#dddddd"},
		},
		{
			Name:   "tron",
			Colors: model.Palette{Background: "#242B33", Primary: "#EFFBFF", Accent: "#6EE2FF"},
		},
		{
			Name:   "blues",
			Colors: model.Palette{Background: "#2B2C56", Primary: "#EFF1FC", Accent: "#6677EB"},
		},
		{
			Name:   "passion",
			Colors: model.Palette{Background: "#f5f5f5", Primary: "#12005e", Accent: "#8e24aa"},
		},
		{
			Name:   "chalk",
			Colors: model.Palette{Background: "#263238", Primary: "#AABBC3", Accent: "#FF869A"},
		},
		{
			Name:   "paper",
			Colors: model.Palette{Background: "#F8F6F1", Primary: "#4C432E", Accent: "#AA9A73"},
		},
		{
			Name:   "neon",
			Colors: model.Palette{Background: "#091833", Primary: "#EFFBFF", Accent: "#ea00d9"},
		},
		{
			Name:   "pumpkin",
			Colors: model.Palette{Background: "#2d3436", Primary: "#EFFBFF", Accent: "#ffa500"},
		},
		{
			Name:   "onedark",
			Colors: model.Palette{Background: "#282c34", Primary: "#dfd9d6", Accent: "#98c379"},
		},
	}
}
