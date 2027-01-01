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

func TestNavigationSubpagesShareAppearanceClasses(t *testing.T) {
	original := define.AppFlags
	defer func() { define.AppFlags = original }()
	t.Chdir(t.TempDir())
	t.Setenv("FLARE_BASELINE", "1")
	handler, err := NewRouter(&model.Flags{Port: 5005, DisableLoginMode: true, EnableOfflineMode: true})
	require.NoError(t, err)
	options, err := data.GetAllSettingsOptions()
	require.NoError(t, err)
	options.Homepage = &model.HomepageOptions{BookmarkLayout: "sections", MobileBookmarkLayout: "compact", NavigationTextSize: "large", DesktopColumns: "6", HideAppDescriptions: true}
	require.True(t, data.UpdateAppearance(options))
	for _, path := range []string{"/", "/bookmarks", "/applications"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		require.Equal(t, 200, rec.Code)
		for _, class := range []string{"bookmark-layout-sections", "mobile-bookmarks-compact", "navigation-text-large", "desktop-columns-6", "hide-app-descriptions"} {
			require.Regexp(t, `<body[^>]*class=[^>]*`+class, rec.Body.String())
		}
		// keep-letter-case 已随设置精简移除，大写转换类不应再出现。
		require.NotRegexp(t, `<body[^>]*class=[^>]*app-content-uppercase`, rec.Body.String())
	}
}
