package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/soulteary/flare/config/data"
	"github.com/soulteary/flare/config/define"
	"github.com/soulteary/flare/config/model"
	"github.com/soulteary/flare/internal/favicon"
	"github.com/stretchr/testify/require"
)

func TestAppearanceIconFetchSettings(t *testing.T) {
	original := define.AppFlags
	defer func() { define.AppFlags = original }()
	t.Chdir(t.TempDir())
	t.Setenv("FLARE_BASELINE", "1")
	handler, err := NewRouter(&model.Flags{Port: 5005, DisableLoginMode: true, EnableOfflineMode: true})
	require.NoError(t, err)
	post := func(refresh, retry string) {
		form := url.Values{
			"title":             {"Layout"},
			"icon-refresh-days": {refresh},
			"icon-retry-hours":  {retry},
		}
		req := httptest.NewRequest(http.MethodPost, "/settings/appearance", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		require.Equal(t, 200, rec.Code)
	}
	post("30", "12")
	options, err := data.GetAllSettingsOptions()
	require.NoError(t, err)
	require.Equal(t, 30, options.IconRefreshDays)
	require.Equal(t, 12, options.IconRetryHours)
	// 越界与 0 一律回落默认值
	post("0", "9999")
	options, err = data.GetAllSettingsOptions()
	require.NoError(t, err)
	require.Equal(t, favicon.DefaultIconRefreshDays, options.IconRefreshDays)
	require.Equal(t, favicon.DefaultIconRetryHours, options.IconRetryHours)
}
