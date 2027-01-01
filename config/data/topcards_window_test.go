package data

import (
	"os"
	"testing"

	"github.com/modified7827/flare/config/model"
	"github.com/stretchr/testify/require"
)

// 统计区间持久化：保存 → 重载后值不变；未设置/非法值读取回落默认 30 天。
func TestTopFrequentWindowRoundTrip(t *testing.T) {
	withApplicationVersion(t, "2.0.0")
	t.Chdir(t.TempDir())
	require.NoError(t, os.WriteFile("config.yml", []byte("AppVersion: 2.0.0\n"), 0600))

	// 未设置：读取默认 30。
	options, err := GetAllSettingsOptions()
	require.NoError(t, err)
	require.Equal(t, 30, options.Homepage.FrequentWindowDays())

	for _, tc := range []struct {
		value string
		days  int
	}{
		{"7", 7},
		{"90", 90},
		{"all", 0},
		{"30", 30},
	} {
		require.True(t, UpdateAppearance(model.Application{Homepage: &model.HomepageOptions{TopFrequentWindow: tc.value}}), "保存 %s", tc.value)
		options, err = GetAllSettingsOptions()
		require.NoError(t, err)
		require.Equal(t, tc.days, options.Homepage.FrequentWindowDays(), "重载后区间 %s", tc.value)
	}

	// 非法存量：读取回落 30，不崩。
	require.NoError(t, os.WriteFile("config.yml", []byte("AppVersion: 2.0.0\nHomepage:\n  TopFrequentWindow: bogus\n"), 0600))
	options, err = GetAllSettingsOptions()
	require.NoError(t, err)
	require.Equal(t, 30, options.Homepage.FrequentWindowDays())
}

// Validate 拒绝非法区间值（保存期校验）。
func TestTopFrequentWindowValidate(t *testing.T) {
	require.NoError(t, model.HomepageOptions{TopFrequentWindow: ""}.Validate())
	for _, v := range []string{"7", "30", "90", "all"} {
		require.NoError(t, model.HomepageOptions{TopFrequentWindow: v}.Validate())
	}
	require.Error(t, model.HomepageOptions{TopFrequentWindow: "14"}.Validate())
}
