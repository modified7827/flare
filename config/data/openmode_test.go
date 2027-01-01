package data

import (
	"os"
	"testing"

	"github.com/modified7827/flare/config/model"
	"github.com/stretchr/testify/require"
)

// 打开方式派生：显式值优先；空/非法回落存量布尔（true→new、false→current）。
// 历史值 background 一律按 new 读取（后台打开已归属鼠标中键）。
func TestResolveOpenModeDerivation(t *testing.T) {
	require.Equal(t, "new", model.ResolveOpenMode("", true))
	require.Equal(t, "current", model.ResolveOpenMode("", false))
	require.Equal(t, "new", model.ResolveOpenMode("bogus", true), "非法值按未设置派生")
	for _, explicit := range []string{"current", "new"} {
		require.Equal(t, explicit, model.ResolveOpenMode(explicit, true))
		require.Equal(t, explicit, model.ResolveOpenMode(explicit, false), "显式值优先于布尔")
	}
	require.Equal(t, "new", model.ResolveOpenMode("background", false), "存量 background 读取为 new")
	require.Equal(t, "new", model.ResolveOpenMode("background", true))
}

// 中键行为解析：空/非法回落 background（纯原生），显式 new/current 生效。
func TestResolveMiddleClickMode(t *testing.T) {
	require.Equal(t, "background", model.ResolveMiddleClickMode(""))
	require.Equal(t, "background", model.ResolveMiddleClickMode("bogus"))
	require.Equal(t, "background", model.ResolveMiddleClickMode("background"))
	require.Equal(t, "new", model.ResolveMiddleClickMode("new"))
	require.Equal(t, "current", model.ResolveMiddleClickMode("current"))
}

// 打开方式持久化：mode 与布尔同步写入（非 current 即 true），重载后一致；
// 布尔为零值 false 也必须持久化（显式 current）。
func TestOpenModeRoundTripAndBoolSync(t *testing.T) {
	withApplicationVersion(t, "2.0.0")
	t.Chdir(t.TempDir())
	require.NoError(t, os.WriteFile("config.yml", []byte("AppVersion: 2.0.0\n"), 0600))

	require.True(t, UpdateAppearance(model.Application{
		OpenAppNewTab:      true,
		OpenBookmarkNewTab: false,
		Homepage:           &model.HomepageOptions{AppOpenMode: "new", BookmarkOpenMode: "current", MiddleClickMode: "current"},
	}))
	options, err := GetAllSettingsOptions()
	require.NoError(t, err)
	require.Equal(t, "new", options.Homepage.AppOpenMode)
	require.Equal(t, "current", options.Homepage.BookmarkOpenMode)
	require.True(t, options.OpenAppNewTab, "new 的布尔同步为 true")
	require.False(t, options.OpenBookmarkNewTab, "current 的布尔同步为 false")
	saved, err := os.ReadFile("config.yml")
	require.NoError(t, err)
	require.Contains(t, string(saved), `AppOpenMode: new`)
	require.Contains(t, string(saved), `BookmarkOpenMode: current`)
	// 中键行为持久化：显式值重载后一致；默认（未设置）解析为 background。
	require.Equal(t, "current", options.Homepage.MiddleClickMode)
	require.Contains(t, string(saved), `MiddleClickMode: current`)
	require.Equal(t, "current", model.ResolveMiddleClickMode(options.Homepage.MiddleClickMode))
	require.True(t, UpdateAppearance(model.Application{Homepage: &model.HomepageOptions{MiddleClickMode: "new"}}))
	options, err = GetAllSettingsOptions()
	require.NoError(t, err)
	require.Equal(t, "new", options.Homepage.MiddleClickMode)

	// 悬停开关：默认 false，显式开启持久化，再关闭也持久化。
	require.False(t, options.Homepage.NavHoverMenu, "默认关闭")
	require.True(t, UpdateAppearance(model.Application{Homepage: &model.HomepageOptions{NavHoverMenu: true}}))
	options, err = GetAllSettingsOptions()
	require.NoError(t, err)
	require.True(t, options.Homepage.NavHoverMenu)
	require.True(t, UpdateAppearance(model.Application{Homepage: &model.HomepageOptions{NavHoverMenu: false}}))
	options, err = GetAllSettingsOptions()
	require.NoError(t, err)
	require.False(t, options.Homepage.NavHoverMenu)
}

// Validate 拒绝非法打开方式与中键行为；存量 background 容忍（读取按 new），
// 避免老配置无法保存其他设置。
func TestOpenModeValidate(t *testing.T) {
	require.NoError(t, model.HomepageOptions{AppOpenMode: "", BookmarkOpenMode: ""}.Validate())
	for _, v := range []string{"current", "new", "background"} {
		require.NoError(t, model.HomepageOptions{AppOpenMode: v, BookmarkOpenMode: v}.Validate())
	}
	require.Error(t, model.HomepageOptions{AppOpenMode: "popup"}.Validate())
	require.Error(t, model.HomepageOptions{BookmarkOpenMode: "yes"}.Validate())
	for _, v := range []string{"", "background", "new", "current"} {
		require.NoError(t, model.HomepageOptions{MiddleClickMode: v}.Validate())
	}
	require.Error(t, model.HomepageOptions{MiddleClickMode: "popup"}.Validate())
}
