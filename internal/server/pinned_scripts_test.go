package server

import (
	"crypto/sha256"
	"encoding/base64"
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"
)

// requirePinnedScripts 断言页面内联脚本全部落在 CSP 哈希白名单内。
// 原属搜索引擎测试文件，功能删除后作为通用 CSP 卫士保留。
func requirePinnedScripts(t *testing.T, policy, body string) {
	t.Helper()
	scripts := regexp.MustCompile(`<script>([\s\S]*?)</script>`).FindAllStringSubmatch(body, -1)
	if len(scripts) == 0 {
		require.Contains(t, policy, "script-src 'none'")
		return
	}
	for _, script := range scripts {
		sum := sha256.Sum256([]byte(script[1]))
		require.Contains(t, policy, "'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'")
	}
	require.NotContains(t, policy, "unsafe-inline")
}
