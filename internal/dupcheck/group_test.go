package dupcheck

import (
	"testing"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/model"
)

// 分组规则单测不依赖数据层文件——直接构造 collectItems 的纯逻辑等价物太重，
// 这里改为测桶规则核心：同 host+path 的命中/不命中矩阵用 normalize 输出模拟。
// 端到端（含数据层）覆盖在 internal/server 的页面测试。

func TestKeyWithoutQuery(t *testing.T) {
	if got := keyWithoutQuery("example.com/p?a=1"); got != "example.com/p" {
		t.Error(got)
	}
	if got := keyWithoutQuery("example.com/p"); got != "example.com/p" {
		t.Error(got)
	}
}

func TestQueryPairs(t *testing.T) {
	p := queryPairs("example.com/p?a=1&b=2")
	if !p["a=1"] || !p["b=2"] || len(p) != 2 {
		t.Errorf("pairs=%v", p)
	}
	if len(queryPairs("example.com/p")) != 0 {
		t.Error("empty query should yield no pairs")
	}
}

// 数据层端到端夹具：临时工作目录 + Save* API，与 config/data 测试同一隔离模式。
func writeFixture(t *testing.T, apps, bookmarks model.Bookmarks) {
	t.Helper()
	t.Chdir(t.TempDir())
	if !data.SaveFavoriteBookmarks(apps) {
		t.Fatal("save apps")
	}
	if !data.SaveNormalBookmarks(bookmarks) {
		t.Fatal("save bookmarks")
	}
}



func TestExactGroupsPerCollection(t *testing.T) {
	writeFixture(t,
		model.Bookmarks{Items: []model.Bookmark{
			{Name: "A1", URL: "https://dup.example.com/page"},
			{Name: "A2", URL: "https://dup.example.com/page?utm_source=x"},
			{Name: "A3", URL: "https://other.example.com/x?id=1"},
			{Name: "A4", URL: "https://other.example.com/x?id=1&extra=2"},
			{Name: "A5", URL: "https://other.example.com/x?id=1"},
			{Name: "Solo", URL: "https://solo.example.com/"},
		}},
		model.Bookmarks{
			Categories: []model.Category{{ID: "cat1", Name: "分组一"}},
			Items: []model.Bookmark{
				{Name: "B1", URL: "https://dup.example.com/page", Category: "cat1"},
				{Name: "B2", URL: "https://dup.example.com/page", Category: "cat1"},
				{Name: "AppSameURL", URL: "https://dup.example.com/page", Category: "cat1"},
			},
		})
	groups := ExactGroups()
	// apps: A1/A2 归一同 key（utm 剥除）→ 一组；A3/A5 完全相同 → 一组
	// bookmarks: B1/B2/B3 同 URL → 一组
	// 跨集合同 URL（apps 的 dup.example.com/page 与 bookmarks 的）不得合并成组
	var appsDup, appsOther, bmDup int
	for _, g := range groups {
		for _, it := range g.Items {
			if it.Collection == "apps" && it.Name == "A1" {
				appsDup = len(g.Items)
			}
			if it.Collection == "apps" && it.Name == "A3" {
				appsOther = len(g.Items)
			}
			if it.Collection == "bookmarks" && it.Name == "B1" {
				bmDup = len(g.Items)
			}
		}
	}
	if appsDup != 2 {
		t.Errorf("apps A1 组大小 = %d, want 2", appsDup)
	}
	if appsOther != 2 {
		t.Errorf("apps A3 组大小 = %d, want 2（A3/A5 精确重复；A4 参数不同不算）", appsOther)
	}
	if bmDup != 3 {
		t.Errorf("bookmarks 组大小 = %d, want 3", bmDup)
	}
	// 跨集合不算重复：若 apps+bookmarks 合并，组会 ≥5 条——上面已隐含验证
}

func TestSuspectGroupsRules(t *testing.T) {
	writeFixture(t,
		model.Bookmarks{Items: []model.Bookmark{
			{Name: "A1", URL: "https://dup.example.com/page"},
			{Name: "A2", URL: "https://dup.example.com/page?utm_source=x"},
			{Name: "A3", URL: "https://other.example.com/x?id=1"},
			{Name: "A4", URL: "https://other.example.com/x?id=1&extra=2"},
			{Name: "A5", URL: "https://other.example.com/x?id=1"},
		}},
		model.Bookmarks{})
	groups := SuspectGroups()
	// other.example.com/x：A3/A5 是精确重复（进 confirmed），A4 (?id=1&extra=2)
	// 与 A3 共享 param id=1 ——但 A3 的 key 已被精确命中排除；桶里只剩 A4 一条 → 不成组
	for _, g := range groups {
		for _, it := range g.Items {
			if it.Name == "A4" {
				t.Errorf("A4 不应单独成疑似组（同 key 精确重复的已被排除）: %+v", g)
			}
		}
	}
}

func TestSuspectRuleEmptyQuery(t *testing.T) {
	// 规则 A：一边无查询参数一边有
	writeFixture(t, model.Bookmarks{Items: []model.Bookmark{
		{Name: "N1", URL: "https://s.example.com/p"},
		{Name: "N2", URL: "https://s.example.com/p?ref=keepme"},
	}}, model.Bookmarks{})
	// ref 不在跟踪黑名单——保留参数；但规则 A 看的是 key 是否含 ?
	// N1 key 无 ?，N2 key 有 ? → 疑似命中
	groups := SuspectGroups()
	found := false
	for _, g := range groups {
		if len(g.Items) == 2 {
			found = true
		}
	}
	if !found {
		t.Error("规则 A 未命中：无参/有参对")
	}
}

func TestSuspectRuleNoSharedParam(t *testing.T) {
	// 反面案例：?v=A vs ?v=B 什么都不共享——不命中
	writeFixture(t, model.Bookmarks{Items: []model.Bookmark{
		{Name: "V1", URL: "https://video.example.com/watch?v=AAA"},
		{Name: "V2", URL: "https://video.example.com/watch?v=BBB"},
	}}, model.Bookmarks{})
	for _, g := range SuspectGroups() {
		for _, it := range g.Items {
			if it.Name == "V1" || it.Name == "V2" {
				t.Errorf("无共享参数对不应命中疑似: %+v", g)
			}
		}
	}
}

func TestSuspectRuleSharedParam(t *testing.T) {
	// 规则 B：共享至少一个相同 param=value
	writeFixture(t, model.Bookmarks{Items: []model.Bookmark{
		{Name: "S1", URL: "https://shop.example.com/item?id=9&color=red"},
		{Name: "S2", URL: "https://shop.example.com/item?id=9&size=xl"},
	}}, model.Bookmarks{})
	found := false
	for _, g := range SuspectGroups() {
		if len(g.Items) == 2 {
			found = true
		}
	}
	if !found {
		t.Error("规则 B 未命中：共享 id=9 参数对")
	}
}
