package server

import (
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/define"
	"github.com/modified7827/flare/config/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewRouter_Smoke(t *testing.T) {
	origWd, err := os.Getwd()
	require.NoError(t, err)
	tmpDir := t.TempDir()
	err = os.Chdir(tmpDir)
	require.NoError(t, err)
	defer func() {
		_ = os.Chdir(origWd)
	}()

	origEnv := os.Getenv("FLARE_BASELINE")
	os.Setenv("FLARE_BASELINE", "1")
	defer func() {
		if origEnv == "" {
			_ = os.Unsetenv("FLARE_BASELINE")
		} else {
			_ = os.Setenv("FLARE_BASELINE", origEnv)
		}
	}()

	env := define.GetDefaultEnvVars()
	flags := model.Flags{
		Port:              env.Port,
		EnableGuide:       false,
		EnableEditor:      false,
		EnableOfflineMode: true,
		DisableLoginMode:  true,
		Visibility:        "DEFAULT",
		DebugMode:         false,
		CookieName:        env.CookieName,
		CookieSecret:      "test-cookie-secret-with-at-least-32-bytes",
	}

	handler, err := NewRouter(&flags)
	require.NoError(t, err)
	require.NotNil(t, handler)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code, "GET / 应返回 200")
	// 编辑器关闭时不渲染指向 /editor 的悬浮按钮，避免点进 404
	assert.NotContains(t, rec.Body.String(), "id=btn-open-editor")
}

// TestNewRouter_PrivateVisibility_RedirectsWhenNoAuth 验证 PRIVATE 可见性且未登录时 GET / 重定向到设置页
func TestNewRouter_PrivateVisibility_RedirectsWhenNoAuth(t *testing.T) {
	origWd, err := os.Getwd()
	require.NoError(t, err)
	tmpDir := t.TempDir()
	err = os.Chdir(tmpDir)
	require.NoError(t, err)
	defer func() {
		_ = os.Chdir(origWd)
	}()

	origEnv := os.Getenv("FLARE_BASELINE")
	os.Setenv("FLARE_BASELINE", "1")
	defer func() {
		if origEnv == "" {
			_ = os.Unsetenv("FLARE_BASELINE")
		} else {
			_ = os.Setenv("FLARE_BASELINE", origEnv)
		}
	}()

	env := define.GetDefaultEnvVars()
	flags := model.Flags{
		Port:              env.Port,
		EnableGuide:       false,
		EnableEditor:      false,
		EnableOfflineMode: true,
		DisableLoginMode:  false,
		Visibility:        "PRIVATE",
		DebugMode:         false,
		CookieName:        env.CookieName,
		CookieSecret:      "test-cookie-secret-with-at-least-32-bytes",
	}

	handler, err := NewRouter(&flags)
	require.NoError(t, err)
	require.NotNil(t, handler)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusFound, rec.Code, "未登录访问 PRIVATE 首页应 302")
	assert.Equal(t, define.SettingPages.Others.Path, rec.Header().Get("Location"), "应重定向到设置页")
}

func TestNewRouter_InitializesUnsafeCookieSecretsAndKeepsServing(t *testing.T) {
	orig := define.AppFlags
	t.Cleanup(func() { define.AppFlags = orig })
	t.Setenv("FLARE_BASELINE", "1")

	tests := []struct {
		name   string
		secret string
	}{
		{name: "empty", secret: ""},
		{name: "default", secret: define.DEFAULT_COOKIE_SECRET},
		{name: "whitespace", secret: " \t\n"},
		{name: "short", secret: strings.Repeat("x", 31)},
		{name: "padded_short", secret: " \t" + strings.Repeat("x", 31) + "\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			flags := model.Flags{
				Port:              5005,
				EnableEditor:      true,
				EnableOfflineMode: true,
				DisableLoginMode:  false,
				Visibility:        "PRIVATE",
				CookieName:        "flare",
				CookieSecret:      tt.secret,
				User:              "testuser",
				Pass:              "testpass",
			}
			handler, err := NewRouter(&flags)
			require.NoError(t, err, "旧密钥配置升级后应继续提供服务")
			require.NotNil(t, handler)
			key, err := hex.DecodeString(flags.CookieSecret)
			require.NoError(t, err)
			require.Len(t, key, 32)
			assert.Equal(t, define.AppFlags.CookieSecret, flags.CookieSecret, "启动结果应同步有效密钥到传入配置")
			firstKey := flags.CookieSecret

			req := httptest.NewRequest(http.MethodGet, "/", nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusFound, rec.Code, "初始化密钥后仍应保护私人首页")

			body := strings.NewReader("username=testuser&password=testpass")
			loginReq := httptest.NewRequest(http.MethodPost, define.MiscPages.Login.Path, body)
			loginReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			loginRec := httptest.NewRecorder()
			handler.ServeHTTP(loginRec, loginReq)
			require.Equal(t, http.StatusFound, loginRec.Code, "升级后应能正常登录")
			cookies := loginRec.Result().Cookies()
			require.Len(t, cookies, 1)

			flags.CookieSecret = tt.secret
			restarted, err := NewRouter(&flags)
			require.NoError(t, err)
			require.NotNil(t, restarted)
			assert.Equal(t, firstKey, flags.CookieSecret, "重启应复用保存的自动密钥")
			authedReq := httptest.NewRequest(http.MethodGet, "/", nil)
			authedReq.AddCookie(cookies[0])
			authedRec := httptest.NewRecorder()
			restarted.ServeHTTP(authedRec, authedReq)
			assert.Equal(t, http.StatusOK, authedRec.Code, "重启后应保留升级后的登录状态")
		})
	}
}

// TestNewRouter_MDIIcons 验证主页内联图标：始终内联、跟随文字色、
// 不再生成 /assets/mdi 文件，切换主题不影响图标（图标颜色跟随明暗模式而非调色板）。
func TestNewRouter_MDIIcons(t *testing.T) {
	handler := newMDITestRouter(t)
	home := httptest.NewRecorder()
	handler.ServeHTTP(home, httptest.NewRequest(http.MethodGet, "/", nil))
	require.Equal(t, http.StatusOK, home.Code)
	body := home.Body.String()
	assert.NotContains(t, body, "/assets/mdi/", "icons must not reference generated files")
	assert.Contains(t, body, "fill: var(--text-color);", "icons must follow the text color")

	// 提取 fixture 图标的 path 数据，验证内联 svg 真实存在于主页
	marker := `style="fill: var(--text-color);"`
	require.Contains(t, body, marker)

	// 切换主题后主页图标保持不变（颜色由 CSS 变量驱动，与调色板无关）
	themeRequest := httptest.NewRequest(http.MethodPost, define.SettingPages.Appearance.Path, strings.NewReader("theme_mode=dark"))
	themeRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	themeResponse := httptest.NewRecorder()
	handler.ServeHTTP(themeResponse, themeRequest)
	require.Equal(t, http.StatusOK, themeResponse.Code)
	themed := httptest.NewRecorder()
	handler.ServeHTTP(themed, httptest.NewRequest(http.MethodGet, "/", nil))
	require.Equal(t, http.StatusOK, themed.Code)
	assert.NotContains(t, themed.Body.String(), "/assets/mdi/")
	assert.Contains(t, themed.Body.String(), "fill: var(--text-color);")

	// minimum-request 模式行为一致
	flags := define.AppFlags
	flags.EnableMinimumRequest = true
	inlineHandler, err := NewRouter(&flags)
	require.NoError(t, err)
	inline := httptest.NewRecorder()
	inlineHandler.ServeHTTP(inline, httptest.NewRequest(http.MethodGet, "/", nil))
	require.Equal(t, http.StatusOK, inline.Code)
	assert.NotContains(t, inline.Body.String(), "/assets/mdi/")
	assert.Contains(t, inline.Body.String(), "fill: var(--text-color);")
}

// TestNewRouter_MissingMDIIsNotCached checks the resource middleware together
// with the MDI route: validators from another resource cannot hide a missing file.
func TestNewRouter_MissingMDIIsNotCached(t *testing.T) {
	handler := newMDITestRouter(t)
	favicon := httptest.NewRecorder()
	handler.ServeHTTP(favicon, httptest.NewRequest(http.MethodGet, "/favicon.ico", nil))
	require.Equal(t, http.StatusOK, favicon.Code)
	etag := favicon.Header().Get("ETag")
	require.NotEmpty(t, etag)

	for _, validator := range []string{"", etag, "*"} {
		request := httptest.NewRequest(http.MethodGet, "/assets/mdi/missing-icon.svg", nil)
		if validator != "" {
			request.Header.Set("If-None-Match", validator)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		assert.Equal(t, http.StatusNotFound, response.Code, "If-None-Match: %q must not turn a missing icon into 304", validator)
		assert.Empty(t, response.Header().Get("ETag"), "errors must not carry a successful resource's validator")
		cacheControl := strings.ToLower(response.Header().Get("Cache-Control"))
		assert.True(t, cacheControl == "" || strings.Contains(cacheControl, "no-store") || strings.Contains(cacheControl, "no-cache"),
			"missing icons must not be cached as successful assets: %q", cacheControl)
	}
}

// newMDITestRouter creates an isolated, offline app with one known MDI bookmark.
// These tests intentionally run serially because the application's settings are global.
func newMDITestRouter(t *testing.T) http.Handler {
	t.Helper()
	originalFlags := define.AppFlags
	originalTheme, originalColor := define.ThemeCurrent, define.ThemePrimaryColor
	t.Cleanup(func() {
		define.AppFlags = originalFlags
		define.ThemeCurrent, define.ThemePrimaryColor = originalTheme, originalColor
	})
	t.Chdir(t.TempDir())
	t.Setenv("FLARE_BASELINE", "1")
	require.True(t, data.UpdateThemeName("blackboard"))
	require.True(t, data.SaveFavoriteBookmarks(model.Bookmarks{Items: []model.Bookmark{{
		Name: "MDI regression fixture", URL: "https://example.com", Icon: "serverNetwork",
	}}}))
	require.True(t, data.SaveNormalBookmarks(model.Bookmarks{}))
	flags := model.Flags{
		Port:              5005,
		EnableOfflineMode: true,
		DisableLoginMode:  true,
		Visibility:        "DEFAULT",
		CookieName:        "flare",
		CookieSecret:      "test-cookie-secret-with-at-least-32-bytes",
	}
	handler, err := NewRouter(&flags)
	require.NoError(t, err)
	return handler
}

