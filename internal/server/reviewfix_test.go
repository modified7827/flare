package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/define"
	"github.com/modified7827/flare/config/model"
	"github.com/modified7827/flare/internal/settings/account"
	"github.com/stretchr/testify/require"
)

// navCSRFForTest 走真实 CSRF 签发流程：GET /navigation/csrf 拿 token 与 preauth cookie。
// navPost 直接 POST JSON。测试路由未启用持久化安全仓库时
// AuthRequired 在免登录模式下直放（无 CSRF 强制），与线上受信写入同路径。
func navPost(t *testing.T, handler http.Handler, path, payload string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func reviewRouter(t *testing.T) http.Handler {
	t.Helper()
	original := define.AppFlags
	t.Cleanup(func() { define.AppFlags = original })
	t.Chdir(t.TempDir())
	t.Setenv("FLARE_BASELINE", "1")
	handler, err := NewRouter(&model.Flags{Port: 5005, DisableLoginMode: true, EnableOfflineMode: true, Visibility: "DEFAULT"})
	require.NoError(t, err)
	return handler
}

// ---- 修复 5：API 更新 name 取 trimmed name，缺省才用 title，绝不拼接 ----
func TestAPIUpdateNameNotConcatenated(t *testing.T) {
	handler := newAPIRouter(t)
	require.True(t, data.UpdateAPIEnabled(true))
	token := "test-api-token-0123456789abcdef"

	rec := apiCall(t, handler, http.MethodPost, "/api/bookmarks", `{"url":"https://n.example","name":"orig"}`, token)
	require.Equal(t, 201, rec.Code)

	// 同时携带 name 与 title：name 胜出且不拼接
	rec = apiCall(t, handler, http.MethodPatch, "/api/bookmarks", `{"url":"https://n.example","name":"  Alpha  ","title":"Beta"}`, token)
	require.Equal(t, 200, rec.Code)
	nameOf := func() string {
		doc, _, err := data.BookmarkSnapshot("bookmarks")
		require.NoError(t, err)
		for _, b := range doc.Items {
			if b.URL == "https://n.example" {
				return b.Name
			}
		}
		return ""
	}
	require.Equal(t, "Alpha", nameOf())

	// 仅携带 title：title 作为别名生效
	rec = apiCall(t, handler, http.MethodPatch, "/api/bookmarks", `{"url":"https://n.example","title":"OnlyTitle"}`, token)
	require.Equal(t, 200, rec.Code)
	require.Equal(t, "OnlyTitle", nameOf())
}

// ---- 修复 6：API 删除 collection 取 body，缺省才用 query，绝不拼接 ----
func TestAPIDeleteCollectionNotConcatenated(t *testing.T) {
	handler := newAPIRouter(t)
	require.True(t, data.UpdateAPIEnabled(true))
	token := "test-api-token-0123456789abcdef"

	rec := apiCall(t, handler, http.MethodPost, "/api/bookmarks", `{"url":"https://b.example","name":"bk"}`, token)
	require.Equal(t, 201, rec.Code)
	rec = apiCall(t, handler, http.MethodPost, "/api/bookmarks", `{"url":"https://a.example","name":"ap","collection":"apps"}`, token)
	require.Equal(t, 201, rec.Code)

	// body=bookmarks 而 query=apps：必须删 bookmarks 里的条目（body 优先）
	rec = apiCall(t, handler, http.MethodDelete, "/api/bookmarks?collection=apps", `{"url":"https://b.example","collection":"bookmarks"}`, token)
	require.Equal(t, 200, rec.Code)
	doc, _, err := data.BookmarkSnapshot("bookmarks")
	require.NoError(t, err)
	for _, b := range doc.Items {
		require.NotEqual(t, "https://b.example", b.URL, "body 指定的 bookmarks 条目必须已删")
	}
	apps, _, err := data.BookmarkSnapshot("apps")
	require.NoError(t, err)
	found := false
	for _, b := range apps.Items {
		if b.URL == "https://a.example" {
			found = true
		}
	}
	require.True(t, found, "query 的 apps 不得影响 body=bookmarks 的删除目标")

	// 仅 query 携带 collection：query 兜底生效
	rec = apiCall(t, handler, http.MethodDelete, "/api/bookmarks?collection=apps", `{"url":"https://a.example"}`, token)
	require.Equal(t, 200, rec.Code)
	apps, _, err = data.BookmarkSnapshot("apps")
	require.NoError(t, err)
	for _, b := range apps.Items {
		require.NotEqual(t, "https://a.example", b.URL, "query 兜底 collection 必须生效")
	}
}

// ---- 修复 1：免登录模式下菜单私有切换被中央守卫拒绝（409），且不落盘 ----
func TestNavPrivateToggleBlockedInNoLogin(t *testing.T) {
	handler := reviewRouter(t)
	require.True(t, data.SaveNormalBookmarks(model.Bookmarks{Items: []model.Bookmark{{Name: "pub", URL: "https://pub.example"}}}))

	rec := navPost(t, handler, "/navigation/private", `{"collection":"bookmarks","url":"https://pub.example","private":true}`)
	require.Equal(t, http.StatusConflict, rec.Code)
	require.Equal(t, "private_needs_login", strings.TrimSpace(rec.Body.String()))

	// 落盘内容未被污染
	doc, _, err := data.BookmarkSnapshot("bookmarks")
	require.NoError(t, err)
	require.False(t, doc.Items[0].Private)

	// 反向（取消私有）不受限——先直接落盘一个私有条目再取消
	require.True(t, data.SaveNormalBookmarks(model.Bookmarks{Items: []model.Bookmark{{Name: "sec", URL: "https://sec.example", Private: true}}}))
	rec = navPost(t, handler, "/navigation/private", `{"collection":"bookmarks","url":"https://sec.example","private":false}`)
	require.Equal(t, http.StatusOK, rec.Code)
	doc, _, err = data.BookmarkSnapshot("bookmarks")
	require.NoError(t, err)
	require.False(t, doc.Items[0].Private)
}

// ---- 修复 4：自动排序下 reorder 409，手动排序正常 ----
func TestNavReorderRejectedWhenAutoSort(t *testing.T) {
	handler := reviewRouter(t)
	require.True(t, data.SaveNormalBookmarks(model.Bookmarks{Items: []model.Bookmark{
		{Name: "a", URL: "https://a.example"}, {Name: "b", URL: "https://b.example"},
	}}))
	payload := `{"collection":"bookmarks","groups":[{"category":"","urls":["https://b.example","https://a.example"]}]}`

	// 手动排序（默认）：允许持久化
	rec := navPost(t, handler, "/navigation/reorder", payload)
	require.Equal(t, http.StatusOK, rec.Code)

	setSort := func(mode string) {
		options, err := data.GetAllSettingsOptions()
		require.NoError(t, err)
		if options.Homepage == nil {
			options.Homepage = &model.HomepageOptions{}
		}
		options.Homepage.NavSort = mode
		require.True(t, data.UpdateAppearance(options))
	}

	// clicks/recent：409 且顺序不被覆盖
	setSort("clicks")
	rec = navPost(t, handler, "/navigation/reorder", payload)
	require.Equal(t, http.StatusConflict, rec.Code)

	setSort("recent")
	rec = navPost(t, handler, "/navigation/reorder", payload)
	require.Equal(t, http.StatusConflict, rec.Code)

	// 回到 manual：恢复允许
	setSort("manual")
	rec = navPost(t, handler, "/navigation/reorder", payload)
	require.Equal(t, http.StatusOK, rec.Code)
}

// ---- 修复 2：模板地址条目的 data-nav-url 携带原始存储地址，href 展开 ----
func TestTemplateURLRawInDataAttributes(t *testing.T) {
	handler := dynamicURLRouter(t, false, "{origin}/target")
	for _, path := range []string{"/", "/bookmarks"} {
		req := httptest.NewRequest(http.MethodGet, "http://host.example:5005"+path, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		require.Contains(t, body, `data-nav-url="{origin}/target"`, "data-nav-url 必须携带原始存储地址")
		require.Contains(t, body, `href="http://host.example:5005/target"`, "href 仍是展开地址")
	}
	// 应用集合同理
	req := httptest.NewRequest(http.MethodGet, "http://host.example:5005/applications", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `data-nav-url="{origin}/target"`)
}

// ---- 修复 3：env 托管字段用生效值校验且不写回 config ----
func accountPost(t *testing.T, handler http.Handler, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	// 保存成功会延迟自重启：必须替换入口并等它触发后再还原，
	// 否则测试进程会重新执行自身，形成无限循环。
	restarted := make(chan struct{}, 1)
	oldExec := account.ExecSelf
	account.ExecSelf = func() error { restarted <- struct{}{}; return nil }
	req := httptest.NewRequest(http.MethodPost, "/settings/account", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if strings.Contains(rec.Body.String(), "已保存") {
		select {
		case <-restarted:
		case <-time.After(5 * time.Second):
			t.Fatal("保存成功但未触发自重启")
		}
	}
	account.ExecSelf = oldExec
	return rec
}

func TestAccountSaveWithManagedVisibility(t *testing.T) {
	original := define.AppFlags
	t.Cleanup(func() { define.AppFlags = original })
	t.Chdir(t.TempDir())
	t.Setenv("FLARE_BASELINE", "1")
	flags := model.Flags{
		Port: 5005, DisableLoginMode: true, EnableOfflineMode: true, Visibility: "DEFAULT",
		RuntimeInputs: map[string]string{"FLARE_VISIBILITY": "PRIVATE"},
	}
	handler, err := NewRouter(&flags)
	require.NoError(t, err)

	form := url.Values{}
	form.Set("disable-login", "1")
	// visibility 不提交（禁用输入不序列化）——修复前这里被判「取值无效」
	rec := accountPost(t, handler, form)
	require.Equal(t, http.StatusOK, rec.Code, "托管字段缺失不得再判取值无效: %.200s", rec.Body.String())

	// visibility 不写回 config.yml
	options, err := data.GetAllSettingsOptions()
	require.NoError(t, err)
	require.Equal(t, "", options.Visibility, "托管项不得写入 config")
}

func TestAccountManagedSessionLimitsPreserved(t *testing.T) {
	original := define.AppFlags
	t.Cleanup(func() { define.AppFlags = original })
	t.Chdir(t.TempDir())
	t.Setenv("FLARE_BASELINE", "1")
	// 先存入既有时限
	require.True(t, data.UpdateAccessSettings(nil, "", 45, 12))
	flags := model.Flags{
		Port: 5005, DisableLoginMode: true, EnableOfflineMode: true, Visibility: "DEFAULT",
		RuntimeInputs: map[string]string{
			"FLARE_SESSION_IDLE_MINUTES":   "30",
			"FLARE_SESSION_ABSOLUTE_HOURS": "8",
		},
	}
	handler, err := NewRouter(&flags)
	require.NoError(t, err)

	form := url.Values{}
	form.Set("disable-login", "1")
	form.Set("visibility", "DEFAULT")
	// idle/absolute 不提交（托管禁用态）
	rec := accountPost(t, handler, form)
	require.Equal(t, http.StatusOK, rec.Code)

	options, err := data.GetAllSettingsOptions()
	require.NoError(t, err)
	require.Equal(t, 45, options.SessionIdleMinutes, "托管时限不得被保存抹掉")
	require.Equal(t, 12, options.SessionAbsoluteHours, "托管时限不得被保存抹掉")
}

func TestAccountUnmanagedSessionLimitsStillUpdate(t *testing.T) {
	original := define.AppFlags
	t.Cleanup(func() { define.AppFlags = original })
	t.Chdir(t.TempDir())
	t.Setenv("FLARE_BASELINE", "1")
	handler, err := NewRouter(&model.Flags{Port: 5005, DisableLoginMode: true, EnableOfflineMode: true, Visibility: "DEFAULT"})
	require.NoError(t, err)

	form := url.Values{}
	form.Set("disable-login", "1")
	form.Set("visibility", "DEFAULT")
	form.Set("idle-minutes", "20")
	form.Set("absolute-hours", "6")
	rec := accountPost(t, handler, form)
	require.Equal(t, http.StatusOK, rec.Code)

	options, err := data.GetAllSettingsOptions()
	require.NoError(t, err)
	require.Equal(t, 20, options.SessionIdleMinutes)
	require.Equal(t, 6, options.SessionAbsoluteHours)
}
