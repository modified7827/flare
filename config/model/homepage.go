package model

import "fmt"

// HomepageOptions controls presentation without changing stored bookmark order.
// Encode zero values explicitly so a settings merge can reset previous choices.
type HomepageOptions struct {
	BookmarkLayout     string `yaml:"BookmarkLayout"`
	DesktopColumns     string `yaml:"DesktopColumns"`
	CategoryNavigation string `yaml:"CategoryNavigation"`
	// DefaultCategory：tabs 导航模式下无查询参数落地时的默认分类 ID；
	// 空值表示「全部」。失效 ID 在渲染期自然回退到全部，无需校验。
	DefaultCategory      string `yaml:"DefaultCategory"`
	MobileBookmarkLayout string `yaml:"MobileBookmarkLayout"`
	// NavSort：条目自动排序。manual（默认，文件顺序=拖拽结果）、
	// clicks（最常访问）、recent（最近添加）。
	NavSort             string `yaml:"NavSort"`
	NavigationTextSize  string `yaml:"NavigationTextSize"`
	TitleSize           string `yaml:"TitleSize"`
	HideAppDescriptions bool   `yaml:"HideAppDescriptions"`
	// TopFrequentCard/TopRecentCard：首页与书签页的「常用书签/最近添加 Top10」
	// 卡片开关。nil = 未设置 = 默认开启；显式 false 必须持久化（omitempty
	// 对指针仅省略 nil，false 值照常编码）。
	TopFrequentCard *bool `yaml:"TopFrequentCard,omitempty"`
	TopRecentCard   *bool `yaml:"TopRecentCard,omitempty"`
	// TopFrequentWindow：「常用书签」统计区间，"7"/"30"/"90"/"all"；
	// 空值或非法值读取时一律按默认 30 天。日桶固定保留 90 天，
	// 区间切换无损。
	TopFrequentWindow string `yaml:"TopFrequentWindow"`
	// NavHoverMenu：管理员条目 ⋯ 菜单悬停自动弹出（仅桌面精细指针生效）。
	NavHoverMenu bool `yaml:"NavHoverMenu"`
	// AppOpenMode/BookmarkOpenMode：点击打开方式，"current"/"new"。
	// 空值按存量布尔派生（true→new、false→current），老配置行为不变；
	// 保存时布尔同步（非 current 即 true），API/测试直接写布尔的路径
	// 不受影响。历史值 "background" 读取时按 "new" 处理。
	AppOpenMode      string `yaml:"AppOpenMode"`
	BookmarkOpenMode string `yaml:"BookmarkOpenMode"`
	// MiddleClickMode：鼠标中键行为，"background"（默认，纯原生）/
	// "new"（新标签页并切换）/"current"（当前页）。空值即 background。
	MiddleClickMode string `yaml:"MiddleClickMode,omitempty"`
	// DialogLayout：弹窗按钮布局，"win"（确定在左，默认）/"mac"（确定在右）。
	// 空值按 win 读取。
	DialogLayout string `yaml:"DialogLayout,omitempty"`
}

// ResolveOpenMode 解析有效打开方式：显式合法值优先；
// 空或非法值回落存量布尔语义。历史值 "background" 一律按 "new"
// 读取——后台打开属于鼠标中键，不再是下拉选项。
func ResolveOpenMode(mode string, legacyNewTab bool) string {
	switch mode {
	case "current", "new":
		return mode
	case "background":
		return "new"
	}
	if legacyNewTab {
		return "new"
	}
	return "current"
}

// ResolveMiddleClickMode 解析有效中键行为：空或非法值回落默认
// "background"（纯原生，不注入任何脚本）。
func ResolveMiddleClickMode(mode string) string {
	switch mode {
	case "new", "current":
		return mode
	}
	return "background"
}

// FrequentWindowDays 返回统计区间天数；0 表示「全部」（全周期 Count）。
// 未设置或非法值回落默认 30 天。
func (o *HomepageOptions) FrequentWindowDays() int {
	if o == nil {
		return 30
	}
	switch o.TopFrequentWindow {
	case "7":
		return 7
	case "90":
		return 90
	case "all":
		return 0
	default:
		return 30
	}
}

// ShowTopFrequentCard 未配置（nil 选项或 nil 字段）时默认开启。
func (o *HomepageOptions) ShowTopFrequentCard() bool {
	return o == nil || o.TopFrequentCard == nil || *o.TopFrequentCard
}

// ShowTopRecentCard 未配置（nil 选项或 nil 字段）时默认开启。
func (o *HomepageOptions) ShowTopRecentCard() bool {
	return o == nil || o.TopRecentCard == nil || *o.TopRecentCard
}

// Validate rejects unsupported choices instead of accepting arbitrary CSS values.
func (o HomepageOptions) Validate() error {
	switch o.BookmarkLayout {
	case "", "groups", "sections":
	default:
		return fmt.Errorf("invalid bookmark layout: %q", o.BookmarkLayout)
	}
	switch o.DesktopColumns {
	case "", "auto", "4", "5", "6", "8":
	default:
		return fmt.Errorf("invalid desktop columns: %q", o.DesktopColumns)
	}
	switch o.CategoryNavigation {
	case "", "all", "tabs":
	default:
		return fmt.Errorf("invalid category navigation: %q", o.CategoryNavigation)
	}
	switch o.MobileBookmarkLayout {
	case "", "single", "compact":
	default:
		return fmt.Errorf("invalid mobile bookmark layout: %q", o.MobileBookmarkLayout)
	}
	switch o.NavSort {
	case "", "manual", "clicks", "recent":
	default:
		return fmt.Errorf("invalid navigation sort: %q", o.NavSort)
	}
	switch o.TopFrequentWindow {
	case "", "7", "30", "90", "all":
	default:
		return fmt.Errorf("invalid frequent window: %q", o.TopFrequentWindow)
	}
	for _, mode := range []struct {
		name  string
		value string
	}{
		{"app open mode", o.AppOpenMode},
		{"bookmark open mode", o.BookmarkOpenMode},
	} {
		switch mode.value {
		case "", "current", "new", "background": // background 为历史值，读取按 new
		default:
			return fmt.Errorf("invalid %s: %q", mode.name, mode.value)
		}
	}
	switch o.MiddleClickMode {
	case "", "background", "new", "current":
	default:
		return fmt.Errorf("invalid middle click mode: %q", o.MiddleClickMode)
	}
	switch o.DialogLayout {
	case "", "win", "mac":
	default:
		return fmt.Errorf("invalid dialog layout: %q", o.DialogLayout)
	}
	switch o.NavigationTextSize {
	case "", "standard", "larger", "large":
	default:
		return fmt.Errorf("invalid navigation text size: %q", o.NavigationTextSize)
	}
	switch o.TitleSize {
	case "", "compact", "standard", "prominent":
	default:
		return fmt.Errorf("invalid title size: %q", o.TitleSize)
	}
	return nil
}

// Classes resolves absent and invalid legacy options to the sequential default.
func (o *HomepageOptions) Classes() string {
	if o == nil {
		return ""
	}
	classes := ""
	if o.BookmarkLayout == "sections" {
		classes += "bookmark-layout-sections "
	}
	switch o.DesktopColumns {
	case "auto", "4", "5", "6", "8":
		classes += "desktop-columns-" + o.DesktopColumns + " "
	}
	if o.MobileBookmarkLayout == "compact" {
		classes += "mobile-bookmarks-compact "
	}
	switch o.NavigationTextSize {
	case "larger", "large":
		classes += "navigation-text-" + o.NavigationTextSize + " "
	}
	switch o.TitleSize {
	case "compact", "prominent":
		classes += "homepage-title-" + o.TitleSize + " "
	}
	if o.HideAppDescriptions {
		classes += "hide-app-descriptions "
	}
	return classes
}
