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

func newLinkRouter(t *testing.T) http.Handler {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("FLARE_BASELINE", "1")
	handler, err := NewRouter(&model.Flags{Port: 5005, DisableLoginMode: true, EnableOfflineMode: true, Visibility: "DEFAULT"})
	require.NoError(t, err)
	return handler
}

func seedDupData(t *testing.T) {
	t.Helper()
	require.True(t, data.SaveFavoriteBookmarks(model.Bookmarks{Items: []model.Bookmark{
		{Name: "A1", URL: "https://dup.example.com/page"},
		{Name: "A2", URL: "https://dup.example.com/page"},
	}}))
	require.True(t, data.SaveNormalBookmarks(model.Bookmarks{
		Categories: []model.Category{{ID: "cat1", Name: "分组一"}},
		Items: []model.Bookmark{
			{Name: "B1", URL: "https://dup.example.com/page", Category: "cat1"},
			{Name: "B2", URL: "https://dup.example.com/page", Category: "cat1"},
			{Name: "solo", URL: "https://solo.example.com/", Category: "cat1"},
		},
	}))
}

func csrfCookieToken(t *testing.T, handler http.Handler) (string, []*http.Cookie) {
	t.Helper()
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/navigation/csrf", nil))
	require.Equal(t, 200, rec.Code)
	body := rec.Body.String()
	start := strings.Index(body, `"token":"`) + len(`"token":"`)
	end := strings.Index(body[start:], `"`) + start
	require.Greater(t, start, len(`"token":"`)-1)
	return body[start:end], rec.Result().Cookies()
}

func linkPost(handler http.Handler, path, token string, cookies []*http.Cookie, payload string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", token)
	for _, ck := range cookies {
		req.AddCookie(ck)
	}
	handler.ServeHTTP(rec, req)
	return rec
}

func scanPageVersion(t *testing.T, handler http.Handler, path string) string {
	t.Helper()
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	require.Equal(t, 200, rec.Code)
	body := rec.Body.String()
	vstart := strings.Index(body, `data-version="`) + len(`data-version="`)
	require.GreaterOrEqual(t, vstart, len(`data-version="`))
	version := body[vstart:]
	idx := strings.Index(version, `"`)
	require.Positive(t, idx)
	return version[:idx]
}

// /duplicates 闲态 + 扫描渲染分组；仅同集合内成组（apps 与 bookmarks 同 URL 不合并）。
func TestDuplicatesPageHTTP(t *testing.T) {
	handler := newLinkRouter(t)
	seedDupData(t)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/duplicates", nil))
	require.Equal(t, 200, rec.Code)
	require.Contains(t, rec.Body.String(), "开始检测")

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/duplicates?scan=1", nil))
	require.Equal(t, 200, rec.Code)
	body := rec.Body.String()
	require.Contains(t, body, "完全重复")
	require.Contains(t, body, "A1")
	require.Contains(t, body, "B1")
	require.Contains(t, body, "data-version=", "版本指纹嵌入页面")
	require.Equal(t, 2, strings.Count(body, "dup-group-head"), "两个集合各自成组共 2 组")
}

// 清理：版本不符 409；删除全部成员被拒 empty_group；正常清理进回收站 source=duplicate，
// 且同 URL 多条只删指定下标那一条（身份安全核心）。
func TestDuplicatesCleanupHTTP(t *testing.T) {
	handler := newLinkRouter(t)
	seedDupData(t)
	token, cookies := csrfCookieToken(t, handler)
	version := scanPageVersion(t, handler, "/duplicates?scan=1")
	require.NotEmpty(t, version)

	bad := linkPost(handler, "/duplicates/cleanup", token, cookies,
		`{"version":"wrong","items":[{"collection":"apps","index":1,"url":"https://dup.example.com/page","name":"A2"}]}`)
	require.Equal(t, 409, bad.Code, bad.Body.String())

	all := linkPost(handler, "/duplicates/cleanup", token, cookies,
		`{"version":"`+version+`","items":[
		{"collection":"apps","index":0,"url":"https://dup.example.com/page","name":"A1"},
		{"collection":"apps","index":1,"url":"https://dup.example.com/page","name":"A2"}]}`)
	require.Equal(t, 409, all.Code)
	require.Contains(t, all.Body.String(), "empty_group")

	ok := linkPost(handler, "/duplicates/cleanup", token, cookies,
		`{"version":"`+version+`","items":[
		{"collection":"apps","index":1,"url":"https://dup.example.com/page","name":"A2"},
		{"collection":"bookmarks","index":1,"url":"https://dup.example.com/page","name":"B2"}]}`)
	require.Equal(t, 200, ok.Code, ok.Body.String())

	apps, err := data.LoadFavoriteBookmarks()
	require.NoError(t, err)
	require.Len(t, apps.Items, 1)
	require.Equal(t, "A1", apps.Items[0].Name)
	bm, err := data.LoadNormalBookmarks()
	require.NoError(t, err)
	require.Len(t, bm.Items, 2, "B1+solo")
	names := map[string]bool{}
	for _, b := range bm.Items {
		names[b.Name] = true
	}
	require.True(t, names["B1"] && names["solo"])

	entries := data.RecycleList()
	require.Len(t, entries, 2)
	byName := map[string]string{}
	for _, e := range entries {
		byName[e.Name] = e.Source
	}
	require.Equal(t, "duplicate", byName["A2"])
	require.Equal(t, "duplicate", byName["B2"])
}

// 身份核对：下标/URL/名称任一不符 → 409 且不误删。
func TestDuplicatesIdentityGuardHTTP(t *testing.T) {
	handler := newLinkRouter(t)
	seedDupData(t)
	token, cookies := csrfCookieToken(t, handler)
	version := scanPageVersion(t, handler, "/duplicates?scan=1")

	rec := linkPost(handler, "/duplicates/cleanup", token, cookies,
		`{"version":"`+version+`","items":[{"collection":"apps","index":1,"url":"https://dup.example.com/page","name":"A1"}]}`)
	require.Equal(t, 409, rec.Code)
	apps, err := data.LoadFavoriteBookmarks()
	require.NoError(t, err)
	require.Len(t, apps.Items, 2, "误删必须未发生")
}

// /deadlinks 页渲染 + /settings/links 302。
func TestDeadlinksPageHTTP(t *testing.T) {
	handler := newLinkRouter(t)
	seedDupData(t)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/deadlinks", nil))
	require.Equal(t, 200, rec.Code)
	body := rec.Body.String()
	require.Contains(t, body, "失效链接")
	require.Contains(t, body, "lp-list")
	require.Contains(t, body, "scan-start", "未扫描时呈开始检测")

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/settings/links", nil))
	require.Equal(t, 302, rec.Code)
	require.Equal(t, "/deadlinks", rec.Header().Get("Location"))
}

// 死链删除：同 URL 两条只删指定下标那条，另一条保留，回收站来源 deadlink。
func TestDeadlinksDeleteHTTP(t *testing.T) {
	handler := newLinkRouter(t)
	seedDupData(t)
	require.True(t, data.SaveLinkCheckResults(map[string]data.LinkCheckEntry{
		"https://dup.example.com/page": {Code: 404, At: 1, Dead: true},
	}))

	token, cookies := csrfCookieToken(t, handler)
	version := scanPageVersion(t, handler, "/deadlinks")
	require.NotEmpty(t, version)

	rec := linkPost(handler, "/deadlinks/delete", token, cookies,
		`{"version":"`+version+`","items":[{"collection":"apps","index":0,"url":"https://dup.example.com/page","name":"A1"}]}`)
	require.Equal(t, 200, rec.Code, rec.Body.String())

	apps, err := data.LoadFavoriteBookmarks()
	require.NoError(t, err)
	require.Len(t, apps.Items, 1)
	require.Equal(t, "A2", apps.Items[0].Name, "同 URL 下只删 index=0 的 A1，保留 A2")

	entries := data.RecycleList()
	require.Len(t, entries, 1)
	require.Equal(t, "A1", entries[0].Name)
	require.Equal(t, "deadlink", entries[0].Source)
}

// dismiss 端点持久化标记。
func TestDeadlinksDismissHTTP(t *testing.T) {
	handler := newLinkRouter(t)
	seedDupData(t)
	require.True(t, data.SaveLinkCheckResults(map[string]data.LinkCheckEntry{
		"https://dup.example.com/page": {Code: 404, At: 1, Dead: true},
	}))
	token, cookies := csrfCookieToken(t, handler)
	rec := linkPost(handler, "/deadlinks/dismiss", token, cookies,
		`{"url":"https://dup.example.com/page","dismissed":true}`)
	require.Equal(t, 200, rec.Code, rec.Body.String())
	entry, ok := data.LinkCheckCache()["https://dup.example.com/page"]
	require.True(t, ok)
	require.True(t, entry.Dismissed)
}
