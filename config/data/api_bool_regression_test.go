package data

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

// 回归：EnableAPI 曾经带 yaml omitempty，merge 补丁时 false 被丢弃、
// 旧 true 节点残留——关闭永远不生效。必须 true→false→重载仍为 false。
func TestUpdateAPIEnabledRoundTripPersistsFalse(t *testing.T) {
	withApplicationVersion(t, "2.0.0")
	t.Chdir(t.TempDir())
	require.NoError(t, os.WriteFile("config.yml", []byte("AppVersion: 2.0.0\nEnableAPI: true\n"), 0600))

	options, err := GetAllSettingsOptions()
	require.NoError(t, err)
	require.True(t, options.EnableAPI)

	require.True(t, UpdateAPIEnabled(false))
	options, err = GetAllSettingsOptions()
	require.NoError(t, err)
	require.False(t, options.EnableAPI, "关闭后重载必须保持 false")

	saved, err := os.ReadFile("config.yml")
	require.NoError(t, err)
	require.Contains(t, string(saved), "EnableAPI: false")

	// 反向：false→true 也必须生效
	require.True(t, UpdateAPIEnabled(true))
	options, err = GetAllSettingsOptions()
	require.NoError(t, err)
	require.True(t, options.EnableAPI)
}
