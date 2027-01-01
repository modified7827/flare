package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/model"
	"github.com/stretchr/testify/require"
)

// apiCall 发起携带/不携带令牌的 JSON 请求。
func apiCall(t *testing.T, handler http.Handler, method, path, body, token string) *httptest.ResponseRecorder {
	t.Helper()
	var rdr *strings.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	} else {
		rdr = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, rdr)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func apiJSON(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	out := map[string]any{}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	return out
}

func newAPIRouter(t *testing.T) http.Handler {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("FLARE_BASELINE", "1")
	t.Setenv("FLARE_API_TOKEN", "test-api-token-0123456789abcdef")
	flags := model.Flags{Port: 5005, DisableLoginMode: true, EnableOfflineMode: true, Visibility: "DEFAULT"}
	handler, err := NewRouter(&flags)
	require.NoError(t, err)
	return handler
}

// TestAPITokenGate 验证开关与令牌门控：关闭 404、无令牌 401、令牌通过。
func TestAPITokenGate(t *testing.T) {
	handler := newAPIRouter(t)

	// health 免令牌且始终可达
	rec := apiCall(t, handler, http.MethodGet, "/api/health", "", "")
	require.Equal(t, 200, rec.Code)
	require.Equal(t, true, apiJSON(t, rec)["ok"])

	// 默认未启用：API 面不可达（404 与未注册同形）
	rec = apiCall(t, handler, http.MethodGet, "/api/bookmarks", "", "test-api-token-0123456789abcdef")
	require.Equal(t, 404, rec.Code)

	// 开启后：无令牌 401、错令牌 401、对令牌 200
	require.True(t, data.UpdateAPIEnabled(true))
	rec = apiCall(t, handler, http.MethodGet, "/api/bookmarks", "", "")
	require.Equal(t, 401, rec.Code)
	rec = apiCall(t, handler, http.MethodGet, "/api/bookmarks", "", "wrong-token-0123456789abcdef")
	require.Equal(t, 401, rec.Code)
	rec = apiCall(t, handler, http.MethodGet, "/api/bookmarks", "", "test-api-token-0123456789abcdef")
	require.Equal(t, 200, rec.Code)
}

// TestAPICreateReadUpdateDelete 全 CRUD 往返：新增→查重→列表→移动→更新→删除。
func TestAPICreateReadUpdateDelete(t *testing.T) {
	handler := newAPIRouter(t)
	require.True(t, data.UpdateAPIEnabled(true))
	token := "test-api-token-0123456789abcdef"

	// 无 scheme 自动补全 + 创建
	rec := apiCall(t, handler, http.MethodPost, "/api/bookmarks", `{"url":"192.168.1.10:9000","name":"nas","category":"内网"}`, token)
	require.Equal(t, 201, rec.Code)
	require.Equal(t, "added", apiJSON(t, rec)["data"].(map[string]any)["action"])

	// 查重命中（key 归一化后等价）
	rec = apiCall(t, handler, http.MethodGet, "/api/bookmarks/check?url=https://192.168.1.10:9000", "", token)
	require.Equal(t, 200, rec.Code)
	require.Equal(t, true, apiJSON(t, rec)["data"].(map[string]any)["exists"])

	// 重复创建默认 409，strategy=update 幂等覆盖
	rec = apiCall(t, handler, http.MethodPost, "/api/bookmarks", `{"url":"https://192.168.1.10:9000"}`, token)
	require.Equal(t, 409, rec.Code)
	rec = apiCall(t, handler, http.MethodPost, "/api/bookmarks", `{"url":"https://192.168.1.10:9000","name":"nas2","strategy":"update"}`, token)
	require.Equal(t, 201, rec.Code)

	// 移动到新分类（自动建分类）
	rec = apiCall(t, handler, http.MethodPost, "/api/bookmarks/move", `{"url":"https://192.168.1.10:9000","category":"工具"}`, token)
	require.Equal(t, 200, rec.Code)

	// 分类列表出现自动创建的分类
	rec = apiCall(t, handler, http.MethodGet, "/api/categories", "", token)
	cats := apiJSON(t, rec)["data"].(map[string]any)["categories"].([]any)
	found := false
	for _, c := range cats {
		if c.(map[string]any)["name"] == "工具" {
			found = true
		}
	}
	require.True(t, found)

	// PATCH 改名字段
	rec = apiCall(t, handler, http.MethodPatch, "/api/bookmarks", `{"url":"https://192.168.1.10:9000","name":"nas-final","desc":"入口"}`, token)
	require.Equal(t, 200, rec.Code)

	// 列表校验最终形态（基线含示例数据，按 URL 找目标条目）
	rec = apiCall(t, handler, http.MethodGet, "/api/bookmarks", "", token)
	items := apiJSON(t, rec)["data"].(map[string]any)["items"].([]any)
	var item map[string]any
	for _, it := range items {
		if it.(map[string]any)["url"] == "https://192.168.1.10:9000" {
			item = it.(map[string]any)
		}
	}
	require.NotNil(t, item)
	require.Equal(t, "nas-final", item["name"])
	require.Equal(t, "入口", item["desc"])
	require.Equal(t, "工具", item["category_name"])

	// 删除 + 复查
	rec = apiCall(t, handler, http.MethodDelete, "/api/bookmarks", `{"url":"https://192.168.1.10:9000"}`, token)
	require.Equal(t, 200, rec.Code)
	rec = apiCall(t, handler, http.MethodDelete, "/api/bookmarks", `{"url":"https://192.168.1.10:9000"}`, token)
	require.Equal(t, 404, rec.Code)
}

// TestAPIPrivateBlockedInNoLogin 免登录模式禁建私有条目（与迁移页同规则）。
func TestAPIPrivateBlockedInNoLogin(t *testing.T) {
	handler := newAPIRouter(t)
	require.True(t, data.UpdateAPIEnabled(true))
	token := "test-api-token-0123456789abcdef"
	rec := apiCall(t, handler, http.MethodPost, "/api/bookmarks", `{"url":"https://x.example","private":true}`, token)
	require.Equal(t, 409, rec.Code)
	require.Equal(t, "private_blocked", apiJSON(t, rec)["error"])
}

// TestAPIAppsCollection 应用集合写入与分类限制。
func TestAPIAppsCollection(t *testing.T) {
	handler := newAPIRouter(t)
	require.True(t, data.UpdateAPIEnabled(true))
	token := "test-api-token-0123456789abcdef"

	rec := apiCall(t, handler, http.MethodPost, "/api/bookmarks", `{"url":"https://git.lan","name":"gitea","collection":"apps"}`, token)
	require.Equal(t, 201, rec.Code)
	rec = apiCall(t, handler, http.MethodGet, "/api/bookmarks?collection=apps", "", token)
	appItems := apiJSON(t, rec)["data"].(map[string]any)["items"].([]any)
	seen := false
	for _, it := range appItems {
		if it.(map[string]any)["name"] == "gitea" {
			seen = true
		}
	}
	require.True(t, seen)

	// apps 无分类语义
	rec = apiCall(t, handler, http.MethodPost, "/api/bookmarks/move", `{"url":"https://git.lan","category":"x","collection":"apps"}`, token)
	require.Equal(t, 400, rec.Code)
}

// TestAPIBatch 批量操作逐项返回、失败不拖垮其他项。
func TestAPIBatch(t *testing.T) {
	handler := newAPIRouter(t)
	require.True(t, data.UpdateAPIEnabled(true))
	token := "test-api-token-0123456789abcdef"

	rec := apiCall(t, handler, http.MethodPost, "/api/batch",
		`{"ops":[{"op":"create","url":"https://a.example","name":"a"},{"op":"create","url":"https://b.example"},{"op":"delete","url":"https://missing.example"}]}`, token)
	require.Equal(t, 200, rec.Code)
	results := apiJSON(t, rec)["data"].(map[string]any)["results"].([]any)
	require.Len(t, results, 3)
	require.Equal(t, true, results[0].(map[string]any)["ok"])
	require.Equal(t, true, results[1].(map[string]any)["ok"])
	require.Equal(t, false, results[2].(map[string]any)["ok"])

	rec = apiCall(t, handler, http.MethodGet, "/api/bookmarks", "", token)
	got := map[string]bool{}
	for _, it := range apiJSON(t, rec)["data"].(map[string]any)["items"].([]any) {
		got[it.(map[string]any)["url"].(string)] = true
	}
	require.True(t, got["https://a.example"])
	require.True(t, got["https://b.example"])
}
