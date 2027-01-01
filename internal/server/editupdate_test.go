package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/model"
	"github.com/stretchr/testify/require"
)

// 编辑模态框服务端：GET /navigation/item 预填 + POST /navigation/update 保存。
// 覆盖：预填原文、逐字段保存、模板地址保留、重复 409、统计迁移、
// 编辑不进回收站、真实删除仍进回收站。

func seedEditFixture(t *testing.T) {
	t.Helper()
	require.True(t, data.SaveNormalBookmarks(model.Bookmarks{
		Categories: []model.Category{{ID: "media", Name: "影音"}, {ID: "ops", Name: "运维"}},
		Items: []model.Bookmark{
			{Name: "小雅", URL: "https://alist.example", Desc: "d1", Icon: "mdi:folder", Category: "media"},
			{Name: "模板站", URL: "https://{hostname}:9090/x", Category: "ops"},
			{Name: "占位", URL: "https://taken.example"},
		},
	}))
}

func navGet(t *testing.T, handler http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func bookmarkByURL(t *testing.T, collection, url string) (model.Bookmark, bool) {
	t.Helper()
	doc, _, err := data.BookmarkSnapshot(collection)
	require.NoError(t, err)
	for _, b := range doc.Items {
		if b.URL == url {
			return b, true
		}
	}
	return model.Bookmark{}, false
}

// 预填：返回存储原文（模板地址不展开）与分组清单。
func TestNavItemPrefill(t *testing.T) {
	handler := reviewRouter(t)
	seedEditFixture(t)

	rec := navGet(t, handler, "/navigation/item?collection=bookmarks&url="+
		"https%3A%2F%2F%7Bhostname%7D%3A9090%2Fx")
	require.Equal(t, 200, rec.Code)
	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, "模板站", body["name"])
	require.Equal(t, "https://{hostname}:9090/x", body["url"], "模板地址原样返回")
	require.Equal(t, "ops", body["category"])
	cats, ok := body["categories"].([]any)
	require.True(t, ok)
	require.Len(t, cats, 2)

	rec = navGet(t, handler, "/navigation/item?collection=bookmarks&url=https%3A%2F%2Fmissing.example")
	require.Equal(t, 404, rec.Code)
}

// 逐字段保存：名称/描述/图标/分组（链接不变时模板地址原样存活）。
func TestNavUpdateSavesFieldsAndPreservesTemplateURL(t *testing.T) {
	handler := reviewRouter(t)
	seedEditFixture(t)

	rec := navPost(t, handler, "/navigation/update", `{
		"collection":"bookmarks","url":"https://{hostname}:9090/x",
		"name":"新名字","new_url":"https://{hostname}:9090/x",
		"desc":"新描述","icon":"mdi:star","category":"media"}`)
	require.Equal(t, 200, rec.Code)

	b, ok := bookmarkByURL(t, "bookmarks", "https://{hostname}:9090/x")
	require.True(t, ok)
	require.Equal(t, "新名字", b.Name)
	require.Equal(t, "新描述", b.Desc)
	require.Equal(t, "mdi:star", b.Icon)
	require.Equal(t, "media", b.Category)
	require.Equal(t, "https://{hostname}:9090/x", b.URL, "模板地址按原文保留")

	// 清空分组（未分组）
	rec = navPost(t, handler, "/navigation/update", `{
		"collection":"bookmarks","url":"https://{hostname}:9090/x",
		"name":"新名字","new_url":"https://{hostname}:9090/x","category":""}`)
	require.Equal(t, 200, rec.Code)
	b, _ = bookmarkByURL(t, "bookmarks", "https://{hostname}:9090/x")
	require.Equal(t, "", b.Category)
}

// 重复链接：409。
func TestNavUpdateDuplicateConflict(t *testing.T) {
	handler := reviewRouter(t)
	seedEditFixture(t)

	rec := navPost(t, handler, "/navigation/update", `{
		"collection":"bookmarks","url":"https://alist.example",
		"name":"小雅","new_url":"https://taken.example"}`)
	require.Equal(t, 409, rec.Code)

	// 未发生变化
	b, _ := bookmarkByURL(t, "bookmarks", "https://alist.example")
	require.Equal(t, "小雅", b.Name)
}

// 未知分组：400。
func TestNavUpdateBadCategory(t *testing.T) {
	handler := reviewRouter(t)
	seedEditFixture(t)

	rec := navPost(t, handler, "/navigation/update", `{
		"collection":"bookmarks","url":"https://alist.example",
		"name":"小雅","category":"nonexistent"}`)
	require.Equal(t, 400, rec.Code)
}

// 名称必填与无 scheme 自动补 https://。
func TestNavUpdateValidation(t *testing.T) {
	handler := reviewRouter(t)
	seedEditFixture(t)

	rec := navPost(t, handler, "/navigation/update", `{
		"collection":"bookmarks","url":"https://alist.example","name":"  "}`)
	require.Equal(t, 400, rec.Code)

	rec = navPost(t, handler, "/navigation/update", `{
		"collection":"bookmarks","url":"https://alist.example",
		"name":"小雅","new_url":"nas.lan:8888/x"}`)
	require.Equal(t, 200, rec.Code)
	_, ok := bookmarkByURL(t, "bookmarks", "https://nas.lan:8888/x")
	require.True(t, ok, "无 scheme 自动补 https://")
}

// URL 变更：统计条目随新地址迁移（计数/添加时间保留，不表现为新添加），
// 且不产生回收站条目；真实删除仍进回收站。
func TestNavUpdateURLMoveStatsNoRecycle(t *testing.T) {
	handler := reviewRouter(t)
	seedEditFixture(t)

	// 播种统计：两次点击
	data.RecordNavHit("bookmarks", "https://alist.example")
	data.RecordNavHit("bookmarks", "https://alist.example")
	before := data.NavStatsFor("bookmarks")
	stat, ok := before["https://alist.example"]
	require.True(t, ok)
	require.Equal(t, 2, stat.Count)

	rec := navPost(t, handler, "/navigation/update", `{
		"collection":"bookmarks","url":"https://alist.example",
		"name":"小雅","new_url":"https://alist-new.example"}`)
	require.Equal(t, 200, rec.Code)

	// 统计迁移：新键保留计数与添加时间，旧键删除
	after := data.NavStatsFor("bookmarks")
	moved, ok := after["https://alist-new.example"]
	require.True(t, ok, "统计应随新 URL 迁移")
	require.Equal(t, 2, moved.Count)
	require.Equal(t, stat.Added, moved.Added, "添加时间保留——不得表现为新添加")
	_, ok = after["https://alist.example"]
	require.False(t, ok, "旧统计键已删除")

	// 无回收站条目（编辑不是删除）
	require.Empty(t, data.RecycleList(), "URL 编辑不得产生回收站条目")

	// 真实删除仍进回收站
	rec = navPost(t, handler, "/navigation/delete", `{"collection":"bookmarks","url":"https://alist-new.example"}`)
	require.Equal(t, 200, rec.Code)
	entries := data.RecycleList()
	require.Len(t, entries, 1)
	require.Equal(t, "https://alist-new.example", entries[0].URL)
}

// 编辑模板地址为另一个模板地址：替换校验接受。
func TestNavUpdateAcceptsTemplateURL(t *testing.T) {
	handler := reviewRouter(t)
	seedEditFixture(t)

	rec := navPost(t, handler, "/navigation/update", `{
		"collection":"bookmarks","url":"https://alist.example",
		"name":"小雅","new_url":"https://{origin}/media"}`)
	require.Equal(t, 200, rec.Code, "模板地址在编辑器兼容范围内应被接受")
	_, ok := bookmarkByURL(t, "bookmarks", "https://{origin}/media")
	require.True(t, ok)

	// 危险协议拒绝
	rec = navPost(t, handler, "/navigation/update", `{
		"collection":"bookmarks","url":"https://taken.example",
		"name":"占位","new_url":"javascript:alert(1)"}`)
	require.Equal(t, 400, rec.Code)
}
