package linkcheckui

import (
	"strings"
	"testing"
)

// TestScriptSourcesAreLF 守卫 CSP 哈希前提：浏览器按 HTML 解析器归一化后的
// LF 字节验哈希，内联脚本源文件出现 CR 必然导致哈希不匹配、脚本被阻止。
func TestScriptSourcesAreLF(t *testing.T) {
	if strings.ContainsRune(probeSource, '') {
		t.Error("link-probe.js 含 CR 字符：CSP 内联脚本必须保持 LF 行尾")
	}
}
