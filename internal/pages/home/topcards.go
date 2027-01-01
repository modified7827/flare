package home

import (
	"html"
	"html/template"
	"sort"
	"strings"
	"time"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/model"
	"github.com/modified7827/flare/internal/fn"
	"github.com/modified7827/flare/internal/i18n"
)

// 「常用书签 Top10」「最近添加 Top10」特殊卡片：固定在书签分组流最前，
// 内容来自与分组渲染完全相同的可见性过滤条目集（匿名视图已剔除私有项，
// 私有分类条目与分组渲染同样按 Private 处理），不参与管理交互。

const topCardLimit = 10

type topCardEntry struct {
	item  model.Bookmark
	stat  data.NavStat
	order int
}

// renderBookmarkTopCards 输出两张统计卡片的 HTML；两张都被关闭时返回空。
// 无条目的卡片整张不输出（服务端）：空卡片没有信息价值，
// 全部为空时流容器回退原始瀑布布局。
func renderBookmarkTopCards(view data.NavigationView, options *model.Application, info *fn.DynamicURL) template.HTML {
	if options == nil {
		return ""
	}
	showFrequent := options.Homepage.ShowTopFrequentCard()
	showRecent := options.Homepage.ShowTopRecentCard()
	if !showFrequent && !showRecent {
		return ""
	}
	stats := data.NavStatsFor("bookmarks")
	matches := view.Matches("", false, "", func(raw string) string { return expandNavigationURL(raw, info) })
	privateCategories := make(map[string]bool)
	for _, c := range view.Categories() {
		privateCategories[c.ID] = c.Private
	}
	entries := make([]topCardEntry, 0, len(matches))
	for order, index := range matches {
		bookmark := view.Item(index)
		bookmark.Private = bookmark.Private || privateCategories[bookmark.Category]
		entries = append(entries, topCardEntry{item: bookmark, stat: stats[bookmark.URL], order: order})
	}

	b, ok := builderPool.Get().(*strings.Builder)
	if !ok {
		b = &strings.Builder{}
	}
	b.Reset()
	defer releaseNavigationBuilder(b)
	growNavigationBuilder(b, 2048)
	if showFrequent {
		now := time.Now()
		windowDays := options.Homepage.FrequentWindowDays()
		frequent := make([]topCardEntry, 0, topCardLimit)
		for _, e := range entries {
			if windowCount(e.stat, windowDays, now) > 0 {
				frequent = append(frequent, e)
			}
		}
		sort.SliceStable(frequent, func(i, j int) bool {
			return usageOrder(frequent[i].item.Name, frequent[j].item.Name, frequent[i].stat, frequent[j].stat, true, true, windowDays, now)
		})
		if len(frequent) > topCardLimit {
			frequent = frequent[:topCardLimit]
		}
		if len(frequent) > 0 {
		writeTopCard(b, "frequent", i18n.T(options.Locale, "top_card_frequent"), frequent, options, info, true, windowDays, now, i18n.T(options.Locale, frequentWindowLocaleKey(windowDays)))
	}
	}
	if showRecent {
		recent := make([]topCardEntry, 0, topCardLimit)
		for _, e := range entries {
			if e.stat.Added > 0 {
				recent = append(recent, e)
			}
		}
		// 纯添加时间降序；时间相同稳定保持文件顺序。
		sort.SliceStable(recent, func(i, j int) bool {
			return recent[i].stat.Added > recent[j].stat.Added
		})
		if len(recent) > topCardLimit {
			recent = recent[:topCardLimit]
		}
		if len(recent) > 0 {
		writeTopCard(b, "recent", i18n.T(options.Locale, "top_card_recent"), recent, options, info, false, 0, time.Now(), "")
	}
	}
	// #nosec G203 -- 与分组渲染同一 writeBookmarkItemEx 出口，名称/URL 均转义。
	return template.HTML(b.String())
}

// bookmarkFlowOpen 是分组渲染写入的书签流容器开标签（见 bookmark.go 三处）。
const bookmarkFlowOpen = `<div class="bookmark-groups-flow">`

// injectBookmarkTopCards 把统计卡片注入分组流内部最前——卡片与分组卡片是
// 同一容器内的普通兄弟节点，自然参与行式换行/多列瀑布/区块布局，
// 间距、浮动塌缩等行为与分组完全一致（独立包装容器曾因浮动子元素塌缩
// 导致卡片与下方分组叠贴）。分组片段可缓存、卡片逐请求渲染，注入在
// 缓存读取之后的字符串层完成，缓存条目不受污染。
// 片段中没有流容器（无任何分组）时退化为卡片自带包装。
func injectBookmarkTopCards(fragment, cards template.HTML) template.HTML {
	if cards == "" {
		return fragment
	}
	raw := string(fragment)
	if idx := strings.Index(raw, bookmarkFlowOpen); idx >= 0 {
		pos := idx + len(bookmarkFlowOpen)
		// #nosec G203 -- 两侧均为服务端渲染的已转义 HTML。
		return template.HTML(raw[:pos] + string(cards) + raw[pos:])
	}
	// #nosec G203 -- 同上。
	return template.HTML(bookmarkFlowOpen + string(cards) + `</div>` + raw)
}

// writeTopCard 输出单张卡片。容器复用 bookmark-group-container 的卡片视觉，
// 但刻意不带 data-nav-category、标题不用 bookmark-group-title 类——
// nav-admin.js 的分组拖拽/「+」按钮/分类重排全部以此两类选择器为锚点。
func writeTopCard(b *strings.Builder, kind, title string, entries []topCardEntry, options *model.Application, info *fn.DynamicURL, badge bool, windowDays int, now time.Time, subtitle string) {
	b.WriteString(`<div class="bookmark-group-container bookmark-top-card pull-left" data-top-card="`)
	b.WriteString(kind)
	b.WriteString(`"><h3 class="top-card-title">`)
	b.WriteString(html.EscapeString(title))
	if subtitle != "" {
		b.WriteString(`<span class="top-card-sub">`)
		b.WriteString(html.EscapeString(subtitle))
		b.WriteString(`</span>`)
	}
	b.WriteString(`</h3><ul class="bookmark-list">`)
	for _, e := range entries {
		count := 0
		if badge {
			count = windowCount(e.stat, windowDays, now)
		}
		writeBookmarkItemEx(b, e.item, options.OpenBookmarkNewTab, options.EnableEncryptedLink, options.IconMode, info, true, count)
	}
	b.WriteString(`</ul></div>`)
}

// frequentWindowLocaleKey 统计区间对应的副标题 i18n 键。
func frequentWindowLocaleKey(windowDays int) string {
	switch windowDays {
	case 7:
		return "top_card_window_7"
	case 90:
		return "top_card_window_90"
	case 0:
		return "top_card_window_all"
	default:
		return "top_card_window_30"
	}
}
