// Package linkcheckui 内嵌链接检查页的浏览器侧探测脚本——
// 内网地址服务端不可达时，由访问者浏览器复核可达性。
package linkcheckui

import (
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"html/template"
	"strings"
)

//go:embed scripts/link-probe.js
var probeSource string

// normalize 让哈希与实际渲染字节一致：html/template 会剥除 JS 注释。
func normalize(source string) string {
	t := template.Must(template.New("link-probe-source").Parse("<script>" + source + "</script>"))
	var out strings.Builder
	if err := t.Execute(&out, nil); err != nil {
		panic(err)
	}
	return strings.TrimSuffix(strings.TrimPrefix(out.String(), "<script>"), "</script>")
}

var probeScript = normalize(probeSource)

func Templates() string {
	return `{{define "link-probe-script"}}` + probeScript + `{{end}}`
}

// Hash 是探测脚本的 CSP 哈希。
func Hash() string {
	sum := sha256.Sum256([]byte(probeScript))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}
