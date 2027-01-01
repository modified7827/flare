package home

import (
	"fmt"
	"html/template"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/model"
	"github.com/stretchr/testify/require"
)

func seedTopCardData(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	require.True(t, data.SaveNormalBookmarks(model.Bookmarks{
		Categories: []model.Category{{ID: "public", Name: "Public"}, {ID: "privatecat", Name: "Secret category", Private: true}},
		Items: []model.Bookmark{
			{Name: "Visible one", URL: "https://visible-one.example", Category: "public"},
			{Name: "Visible two", URL: "https://visible-two.example", Category: "public"},
			{Name: "Hidden explicit", URL: "https://explicit.secret.example", Category: "public", Private: true},
			{Name: "Hidden child", URL: "https://child.secret.example", Category: "privatecat"},
		},
	}))
	// 统计写入当天日桶（窗口计数的现实形态）；added 用固定相对时间即可。
	now := time.Now().Unix()
	today := now / 86400
	require.NoError(t, os.WriteFile("navstats.yml", []byte(fmt.Sprintf(`bookmarks:
  "https://visible-one.example":
    count: 30
    last: %[1]d
    added: 1500
    daily:
      %[2]d: 30
  "https://explicit.secret.example":
    count: 120
    last: %[1]d
    added: 1900
    daily:
      %[2]d: 120
  "https://child.secret.example":
    count: 88
    last: %[1]d
    added: 1800
    daily:
      %[2]d: 88
`, now, today)), 0600))
}

// 统计卡片必须只从可见性过滤后的条目集构建：私有条目即使有点击统计
// 也绝不允许出现在匿名访客的卡片里（否则标题/URL 即泄露）。
func TestTopCardsNeverLeakPrivateItems(t *testing.T) {
	seedTopCardData(t)
	options := &model.Application{ShowBookmarks: true, Locale: "zh"}
	_, anonymousView, err := data.LoadNavigationViews(false, true, false, false)
	require.NoError(t, err)
	cards := string(renderBookmarkTopCards(anonymousView, options, nil))
	require.Contains(t, cards, "Visible one")
	require.NotContains(t, cards, "Hidden")
	require.NotContains(t, cards, "secret.example")
	require.Contains(t, cards, "data-top-card=\"frequent\"")
	require.Contains(t, cards, "data-top-card=\"recent\"")
	// 常用卡片仅一条可见条目，且带徽标（count 30 ≥ 20 → 金）。
	require.Contains(t, cards, "usage-badge tier-gold")
	// 卡片行不得携带管理锚点属性。
	require.NotContains(t, cards, "data-nav-url")
	require.NotContains(t, cards, "data-nav-name")
	require.NotContains(t, cards, `draggable="true"`)
	require.Contains(t, cards, "data-hit-url")
	require.NotContains(t, cards, "data-nav-category")
	require.NotContains(t, cards, "bookmark-group-title\"")
	// 管理员视图则可见私有条目（与分组渲染一致）。
	_, adminView, err := data.LoadNavigationViews(false, true, true, false)
	require.NoError(t, err)
	admin := string(renderBookmarkTopCards(adminView, options, nil))
	require.Contains(t, admin, "Hidden explicit")
	// 徽标超过 99 显示 99+，完整次数保留在 title 提示里（visible-one 30 次不触发）。
	require.Contains(t, admin, `title="120">99+</span>`)
	require.Contains(t, admin, `title="30">30</span>`)
}

func TestTopCardsEmptyStateAndSwitches(t *testing.T) {
	t.Chdir(t.TempDir())
	require.True(t, data.SaveNormalBookmarks(model.Bookmarks{Items: []model.Bookmark{{Name: "Plain", URL: "https://plain.example"}}}))
	options := &model.Application{ShowBookmarks: true, Locale: "zh"}
	_, view, err := data.LoadNavigationViews(false, true, false, false)
	require.NoError(t, err)
	// 无任何统计：无条目的卡片整张不渲染——两张都为空时返回空串。
	cards := string(renderBookmarkTopCards(view, options, nil))
	require.Empty(t, cards)
	require.NotContains(t, cards, "top-card-empty-hint")
	// 显式关闭后不再输出。
	off := false
	options.Homepage = &model.HomepageOptions{TopFrequentCard: &off, TopRecentCard: &off}
	require.Empty(t, string(renderBookmarkTopCards(view, options, nil)))
	// 播种添加统计后「最近添加」有条目：只关一张时另一张仍在。
	options.Homepage = nil
	require.NoError(t, os.WriteFile("navstats.yml", []byte(`bookmarks:
  "https://plain.example":
    count: 0
    added: 1500
`), 0600))
	_, view, err = data.LoadNavigationViews(false, true, false, false)
	require.NoError(t, err)
	require.Contains(t, string(renderBookmarkTopCards(view, options, nil)), "data-top-card")
	options.Homepage = &model.HomepageOptions{TopFrequentCard: &off}
	partial := string(renderBookmarkTopCards(view, options, nil))
	require.NotContains(t, partial, "data-top-card=\"frequent\"")
	require.Contains(t, partial, "data-top-card=\"recent\"")
	// nil 字段 = 默认开启。
	require.True(t, options.Homepage.ShowTopFrequentCard() == false)
	nilOptions := &model.HomepageOptions{}
	require.True(t, nilOptions.ShowTopFrequentCard())
	require.True(t, nilOptions.ShowTopRecentCard())
	var nilHomepage *model.HomepageOptions
	require.True(t, nilHomepage.ShowTopFrequentCard())
	require.True(t, nilHomepage.ShowTopRecentCard())
}

// 统计卡片行必须显式禁拖：li 与锚点都带 draggable="false"，
// 防止管理员把卡片行拖入分组或拖出卡片（锚点原生默认可拖）。
func TestTopCardRowsNotDraggable(t *testing.T) {
	seedTopCardData(t)
	options := &model.Application{ShowBookmarks: true, Locale: "zh"}
	_, view, err := data.LoadNavigationViews(false, true, false, false)
	require.NoError(t, err)
	cards := string(renderBookmarkTopCards(view, options, nil))
	// 卡片有数据行：每行 li 与 a 都显式 draggable="false"。
	require.Contains(t, cards, `<li draggable="false" data-hit-url="https://visible-one.example"`)
	require.Contains(t, cards, `class="bookmark" draggable="false"`)
	// 不得出现 data-nav-url（不参与管理拖拽/菜单锚点）。
	require.NotContains(t, cards, "data-nav-url")
}

func TestInjectBookmarkTopCardsInsideSharedFlow(t *testing.T) {
	fragment := template.HTML(`<div class="bookmark-groups-flow"><div class="bookmark-group-container pull-left" data-nav-category="dev"></div></div>`)
	cards := template.HTML(`<div class="bookmark-group-container bookmark-top-card pull-left" data-top-card="frequent"></div>`)
	out := string(injectBookmarkTopCards(fragment, cards))
	// 卡片必须位于同一流容器内、分组之前（普通兄弟节点，占第 1 位）。
	flowIdx := strings.Index(out, "bookmark-groups-flow")
	cardIdx := strings.Index(out, `data-top-card="frequent"`)
	groupIdx := strings.Index(out, `data-nav-category="dev"`)
	require.Greater(t, cardIdx, flowIdx)
	require.Greater(t, groupIdx, cardIdx)
	// 只注入一次且外流容器总数不变。
	require.Equal(t, 1, strings.Count(out, "bookmark-groups-flow"))
	// 空卡片原样返回；无流容器时退化自带包装。
	require.Equal(t, fragment, injectBookmarkTopCards(fragment, ""))
	fallback := string(injectBookmarkTopCards(template.HTML(""), cards))
	require.Contains(t, fallback, "bookmark-groups-flow")
	require.Contains(t, fallback, `data-top-card="frequent"`)
}

// 常用卡片收录由统计区间驱动：点击全部落在窗口外的条目不出现；
// 切到「全部」区间后凭全周期 Count 回归。
func TestTopCardsFrequentWindowInclusion(t *testing.T) {
	t.Chdir(t.TempDir())
	require.True(t, data.SaveNormalBookmarks(model.Bookmarks{
		Categories: []model.Category{{ID: "public", Name: "Public"}},
		Items: []model.Bookmark{
			{Name: "Stale clicks", URL: "https://stale.example", Category: "public"},
			{Name: "Fresh clicks", URL: "https://fresh.example", Category: "public"},
		},
	}))
	now := time.Now().Unix()
	today := now / 86400
	require.NoError(t, os.WriteFile("navstats.yml", []byte(fmt.Sprintf(`bookmarks:
  "https://stale.example":
    count: 40
    last: %[1]d
    daily:
      %[2]d: 40
  "https://fresh.example":
    count: 2
    last: %[4]d
    daily:
      %[3]d: 2
`, now-40*86400, today-40, today, now-2*86400)), 0600))
	options := &model.Application{ShowBookmarks: true, Locale: "zh"}
	_, view, err := data.LoadNavigationViews(false, true, false, false)
	require.NoError(t, err)
	// 默认 30 天窗口：40 天前的 40 次不计，stale 不进卡片。
	cards := string(renderBookmarkTopCards(view, options, nil))
	require.Contains(t, cards, "Fresh clicks")
	require.NotContains(t, cards, "Stale clicks")
	// 副标题反映区间。
	require.Contains(t, cards, "top-card-sub")
	// 全部区间：凭 Count=40 回归且排在 fresh 之前。
	options.Homepage = &model.HomepageOptions{TopFrequentWindow: "all"}
	all := string(renderBookmarkTopCards(view, options, nil))
	require.Contains(t, all, "Stale clicks")
	require.Less(t, strings.Index(all, "Stale clicks"), strings.Index(all, "Fresh clicks"), "全部区间 40 次应排在 2 次之前")
	// 7 天窗口：2 天前的 fresh 在内、40 天前的 stale 仍在外。
	options.Homepage = &model.HomepageOptions{TopFrequentWindow: "7"}
	week := string(renderBookmarkTopCards(view, options, nil))
	require.Contains(t, week, "Fresh clicks")
	require.NotContains(t, week, "Stale clicks")
}
