package server

import (
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/modified7827/flare/config/model"
	"github.com/stretchr/testify/require"
)

// newSetupApp 构造 StartupStatus=="new" 的引导应用，CompleteSetup 由调用方注入。
func newSetupApp(t *testing.T, complete func(string, string) error) *fiber.App {
	t.Helper()
	flags := &model.Flags{StartupStatus: "new", StartupMessage: "test", CompleteSetup: complete}
	app, err := NewFiberApp(flags)
	require.NoError(t, err)
	return app
}

func setupGet(t *testing.T, app *fiber.App, path string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, path, nil)
	require.NoError(t, err)
	resp, err := app.Test(req)
	require.NoError(t, err)
	return resp
}

func setupPost(t *testing.T, app *fiber.App, body string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, "/setup", strings.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := app.Test(req)
	require.NoError(t, err)
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp, string(raw)
}

func TestSetupRedirectsAllPaths(t *testing.T) {
	app := newSetupApp(t, func(string, string) error { return nil })
	for _, path := range []string{"/", "/login", "/bookmarks", "/api/health"} {
		resp := setupGet(t, app, path)
		require.Equal(t, http.StatusSeeOther, resp.StatusCode, path)
		require.Equal(t, "/setup", resp.Header.Get("Location"), path)
	}
	resp := setupGet(t, app, "/setup")
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestSetupFormRender(t *testing.T) {
	app := newSetupApp(t, func(string, string) error { return nil })
	resp := setupGet(t, app, "/setup")
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	body := string(raw)
	require.Contains(t, body, "创建管理员账号")
	require.Contains(t, body, `name="username"`)
	require.Contains(t, body, `name="password"`)
	require.Contains(t, body, `name="confirm_password"`)
}

func TestSetupRejectsMismatchedPasswords(t *testing.T) {
	var called atomic.Bool
	app := newSetupApp(t, func(string, string) error { called.Store(true); return nil })
	_, body := setupPost(t, app, "username=admin&password=abcdefghijklmnop&confirm_password=different")
	require.Contains(t, body, "两次输入的密码不一致")
	require.False(t, called.Load())
}

func TestSetupPropagatesInitError(t *testing.T) {
	var called atomic.Bool
	app := newSetupApp(t, func(string, string) error { called.Store(true); return fiber.ErrBadRequest })
	_, body := setupPost(t, app, "username=admin&password=abcdefghijklmnop&confirm_password=abcdefghijklmnop")
	require.True(t, called.Load())
	require.Contains(t, body, "初始化失败")
}

func TestSetupSuccessCompletesAndSchedulesRestart(t *testing.T) {
	var gotU, gotP string
	var restarted atomic.Bool
	old := execSelf
	execSelf = func() error { restarted.Store(true); return nil }
	t.Cleanup(func() { execSelf = old })
	app := newSetupApp(t, func(u, p string) error { gotU, gotP = u, p; return nil })
	resp, body := setupPost(t, app, "username=admin&password=abcdefghijklmnop&confirm_password=abcdefghijklmnop")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Contains(t, body, "初始化完成")
	require.Equal(t, "admin", gotU)
	require.Equal(t, "abcdefghijklmnop", gotP)
	require.Eventually(t, restarted.Load, 3*time.Second, 20*time.Millisecond)
}
