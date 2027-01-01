package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/model"
	"github.com/stretchr/testify/require"
)

func newBinRouter(t *testing.T) http.Handler {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("FLARE_BASELINE", "1")
	handler, err := NewRouter(&model.Flags{Port: 5005, DisableLoginMode: true, EnableOfflineMode: true, Visibility: "DEFAULT"})
	require.NoError(t, err)
	return handler
}

// seedBinEntry 确保集合内恰好一个条目再将其删除入站（幂等，可重复调用）。
func seedBinEntry(t *testing.T, collection, name, url, category string) {
	t.Helper()
	require.NoError(t, data.CommitBookmarkMutationSource(collection, func(doc *model.Bookmarks) error {
		if len(doc.Items) == 0 {
			item := model.Bookmark{Name: name, URL: url}
			if category != "" {
				item.Category = category
				if len(doc.Categories) == 0 {
					doc.Categories = []model.Category{{ID: category, Name: category}}
				}
			}
			doc.Items = append(doc.Items, item)
			return nil
		}
		return nil
	}, ""))
	doc, version, err := data.BookmarkSnapshot(collection)
	require.NoError(t, err)
	doc.Items = doc.Items[:0]
	require.NoError(t, data.CommitBookmarkImportChecked(collection, version, doc, nil))
}

// 页面与功能菜单：/recyclebin 200、标题计数、行渲染、来源标签、功能菜单含入口。
func TestRecycleBinPageHTTP(t *testing.T) {
	handler := newBinRouter(t)
	require.True(t, data.SaveNormalBookmarks(model.Bookmarks{
		Categories: []model.Category{{ID: "ops", Name: "运维"}},
		Items:      []model.Bookmark{{Name: "del-me", URL: "https://del.example", Category: "ops"}},
	}))
	seedBinEntry(t, "bookmarks", "del-me", "https://del.example", "ops")

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/recyclebin", nil))
	require.Equal(t, 200, rec.Code)
	body := rec.Body.String()
	require.Contains(t, body, "回收站（1）")
	require.Contains(t, body, "del-me")
	require.Contains(t, body, "https://del.example")
	require.Contains(t, body, "运维", "原位置含分组名")
	require.Contains(t, body, "page-scroller", "同一框架")
	require.Contains(t, body, "lp-modal", "页内确认模态")
	// 功能菜单含回收站卡片
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/features", nil))
	require.Equal(t, 200, rec2.Code)
	require.Contains(t, rec2.Body.String(), "/recyclebin")
}

// 恢复/清除/定期清理路由。
func TestRecycleBinActionsHTTP(t *testing.T) {
	handler := newBinRouter(t)
	require.True(t, data.SaveNormalBookmarks(model.Bookmarks{
		Items: []model.Bookmark{{Name: "a", URL: "https://a.example"}},
	}))
	seedBinEntry(t, "bookmarks", "a", "https://a.example", "")
	entries := data.RecycleList()
	require.Len(t, entries, 1)

	post := func(path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// 恢复
	rec := post("/recyclebin/restore", `{"ids":["`+entries[0].ID+`"]}`)
	require.Equal(t, 200, rec.Code)
	require.Empty(t, data.RecycleList())
	doc, _, err := data.BookmarkSnapshot("bookmarks")
	require.NoError(t, err)
	require.Len(t, doc.Items, 1)

	// 再删再彻底清
	seedBinEntry(t, "bookmarks", "a", "https://a.example", "")
	entries = data.RecycleList()
	require.Len(t, entries, 1)
	rec = post("/recyclebin/purge", `{"ids":["`+entries[0].ID+`"]}`)
	require.Equal(t, 200, rec.Code)
	require.Empty(t, data.RecycleList())

	// older_than_days 边界：0 与超界 400，合法 200
	rec = post("/recyclebin/purge", `{"older_than_days":0}`)
	require.Equal(t, 400, rec.Code)
	rec = post("/recyclebin/purge", `{"older_than_days":3651}`)
	require.Equal(t, 400, rec.Code)
	rec = post("/recyclebin/purge", `{"older_than_days":30}`)
	require.Equal(t, 200, rec.Code)

	// 清空
	seedBinEntry(t, "bookmarks", "a", "https://a.example", "")
	rec = post("/recyclebin/purge", `{"all":true}`)
	require.Equal(t, 200, rec.Code)
	require.Empty(t, data.RecycleList())
}

// 来源捕获端到端：主页删除=manual（空值）、API 删除=api。
func TestRecycleSourcePerPath(t *testing.T) {
	handler := newBinRouter(t)
	t.Setenv("FLARE_API_TOKEN", "test-api-token-0123456789abcdef")
	require.True(t, data.UpdateAPIEnabled(true))
	require.True(t, data.SaveNormalBookmarks(model.Bookmarks{
		Items: []model.Bookmark{
			{Name: "nav", URL: "https://nav.example"},
			{Name: "api", URL: "https://api.example"},
		},
	}))

	// 主页 ⋮ 删除（免登录模式 CSRF 豁免）
	req := httptest.NewRequest(http.MethodPost, "/navigation/delete", strings.NewReader(`{"collection":"bookmarks","url":"https://nav.example"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, 200, rec.Code)

	// API 删除
	rec = apiCall(t, handler, http.MethodDelete, "/api/bookmarks", `{"url":"https://api.example"}`, "test-api-token-0123456789abcdef")
	require.True(t, rec.Code == 200 || rec.Code == 204, "api delete code %d", rec.Code)

	entries := data.RecycleList()
	require.Len(t, entries, 2)
	byURL := map[string]string{}
	for _, e := range entries {
		byURL[e.URL] = e.Source
	}
	require.Equal(t, "", byURL["https://nav.example"], "主页删除=manual（空值）")
	require.Equal(t, "api", byURL["https://api.example"])
}
