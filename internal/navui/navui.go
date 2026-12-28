// Package navui embeds the admin-only navigation enhancements
// (drag sorting + per-item actions menu) delivered to the homepage.
package navui

import (
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"html/template"
	"strings"
)

//go:embed scripts/nav-admin.js
var navAdminSource string

//go:embed scripts/nav-track.js
var navTrackSource string

// normalize 让哈希与实际渲染字节一致：html/template 会剥除 JS 注释。
func normalize(source string) string {
	t := template.Must(template.New("nav-source").Parse("<script>" + source + "</script>"))
	var out strings.Builder
	if err := t.Execute(&out, nil); err != nil {
		panic(err)
	}
	return strings.TrimSuffix(strings.TrimPrefix(out.String(), "<script>"), "</script>")
}

var navAdminScript = normalize(navAdminSource)

var navTrackScript = normalize(navTrackSource)

func Templates() string {
	return `{{define "nav-admin-script"}}` + navAdminScript + `{{end}}` +
		`{{define "nav-track-script"}}` + navTrackScript + `{{end}}`
}

func Hash() string {
	sum := sha256.Sum256([]byte(navAdminScript))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}

// TrackHash 是点击上报脚本的 CSP 哈希；脚本对所有访客注入（排序
// 统计不限管理员），与管理员菜单脚本相互独立。
func TrackHash() string {
	sum := sha256.Sum256([]byte(navTrackScript))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}
