package server

import (
	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/define"
	"github.com/modified7827/flare/config/model"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCategoryNavigationHTTP(t *testing.T) {
	original := define.AppFlags
	defer func() { define.AppFlags = original }()
	t.Chdir(t.TempDir())
	t.Setenv("FLARE_BASELINE", "1")
	handler, err := NewRouter(&model.Flags{Port: 5005, DisableLoginMode: true, EnableOfflineMode: true})
	require.NoError(t, err)
	require.True(t, data.SaveNormalBookmarks(model.Bookmarks{
		Categories: []model.Category{{ID: "alpha", Name: "Alpha"}, {ID: "beta", Name: "Beta"}},
		Items: []model.Bookmark{
			{Name: "Alpha match", URL: "https://alpha", Category: "alpha"},
			{Name: "Beta match", URL: "https://beta", Category: "beta"},
		},
	}))
	options, err := data.GetAllSettingsOptions()
	require.NoError(t, err)
	options.Homepage = &model.HomepageOptions{CategoryNavigation: "tabs"}
	require.True(t, data.UpdateAppearance(options))
	get := func(path string) string {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		require.Equal(t, 200, rec.Code)
		requirePinnedScripts(t, rec.Header().Get("Content-Security-Policy"), rec.Body.String())
		return rec.Body.String()
	}
	output := get("/?category=beta&search=match")
	require.Contains(t, output, ">Beta match<")
	require.NotContains(t, output, ">Alpha match<")
	require.Regexp(t, `name="?category"? value="?beta"?`, output)
	// Category navigation links must not count as matching search results.
	output = get("/?category=beta&search=no-such-entry")
	require.Contains(t, output, "没有找到匹配的书签或应用")
	require.NotContains(t, output, ">Beta match<")
	require.Regexp(t, `name="?category"? value="?beta"?`, output)
	output = get("/bookmarks?category=alpha")
	require.Contains(t, output, ">Alpha match<")
	require.NotContains(t, output, ">Beta match<")
	// 搜索已改为纯 GET 书签筛选：POST 提交方式同步移除。
	output = get("/?search=match&category=alpha")
	require.Contains(t, output, ">Alpha match<")
	require.NotContains(t, output, ">Beta match<")
}
