package data

import (
	"os"
	"testing"

	"github.com/modified7827/flare/config/model"
	"github.com/stretchr/testify/require"
)

// 弹窗按钮布局：空值按 win 读取；win/mac 均可持久化往返；非法值被 Validate 拒绝。
func TestDialogLayoutDefaultsAndRoundTrip(t *testing.T) {
	withApplicationVersion(t, "2.0.0")
	t.Chdir(t.TempDir())
	require.NoError(t, os.WriteFile("config.yml", []byte("AppVersion: 2.0.0\n"), 0600))

	// 未设置：默认 win。
	require.Equal(t, "win", GetDialogLayout())

	// 显式 mac：往返后保持 mac，且 yaml 有显式节点。
	require.True(t, UpdateAppearance(model.Application{Homepage: &model.HomepageOptions{DialogLayout: "mac"}}))
	require.Equal(t, "mac", GetDialogLayout())
	saved, err := os.ReadFile("config.yml")
	require.NoError(t, err)
	require.Contains(t, string(saved), `DialogLayout: mac`)

	// 显式 win：往返后保持 win。
	require.True(t, UpdateAppearance(model.Application{Homepage: &model.HomepageOptions{DialogLayout: "win"}}))
	require.Equal(t, "win", GetDialogLayout())
}

func TestDialogLayoutValidation(t *testing.T) {
	require.NoError(t, model.HomepageOptions{DialogLayout: ""}.Validate())
	require.NoError(t, model.HomepageOptions{DialogLayout: "win"}.Validate())
	require.NoError(t, model.HomepageOptions{DialogLayout: "mac"}.Validate())
	require.Error(t, model.HomepageOptions{DialogLayout: "windows"}.Validate())
}
