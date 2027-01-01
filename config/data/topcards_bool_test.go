package data

import (
	"os"
	"testing"

	"github.com/modified7827/flare/config/model"
	"github.com/stretchr/testify/require"
)

// 统计卡片开关是指针语义：nil=默认开启；显式 false 必须经 yaml 往返后
// 保持 false（omitempty 对指针仅省略 nil）。回归守护「关不掉」类 bug。
func TestTopCardSwitchRoundTripPersistsExplicitFalse(t *testing.T) {
	withApplicationVersion(t, "2.0.0")
	t.Chdir(t.TempDir())
	require.NoError(t, os.WriteFile("config.yml", []byte("AppVersion: 2.0.0\n"), 0600))

	// 未设置：nil → 默认开启。
	options, err := GetAllSettingsOptions()
	require.NoError(t, err)
	require.True(t, options.Homepage.ShowTopFrequentCard())
	require.True(t, options.Homepage.ShowTopRecentCard())

	// 显式关闭：重载后仍为 false，且 yaml 中有显式节点。
	off := false
	require.True(t, UpdateAppearance(model.Application{Homepage: &model.HomepageOptions{TopFrequentCard: &off, TopRecentCard: &off}}))
	options, err = GetAllSettingsOptions()
	require.NoError(t, err)
	require.False(t, options.Homepage.ShowTopFrequentCard())
	require.False(t, options.Homepage.ShowTopRecentCard())
	saved, err := os.ReadFile("config.yml")
	require.NoError(t, err)
	require.Contains(t, string(saved), "TopFrequentCard: false")
	require.Contains(t, string(saved), "TopRecentCard: false")

	// 重新开启：往返后默认开启语义恢复为显式 true。
	on := true
	require.True(t, UpdateAppearance(model.Application{Homepage: &model.HomepageOptions{TopFrequentCard: &on}}))
	options, err = GetAllSettingsOptions()
	require.NoError(t, err)
	require.True(t, options.Homepage.ShowTopFrequentCard())
}
