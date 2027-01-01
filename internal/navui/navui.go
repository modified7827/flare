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

//go:embed scripts/nav-middleclick.js
var navMiddleClickSource string

//go:embed scripts/frame-scroll.js
var frameScrollSource string

//go:embed scripts/masonry.js
var masonrySource string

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

var navMiddleClickScript = normalize(navMiddleClickSource)

var frameScrollScript = normalize(frameScrollSource)

var masonryScript = normalize(masonrySource)

func Templates() string {
	return `{{define "nav-admin-script"}}` + navAdminScript + `{{end}}` +
		`{{define "nav-track-script"}}` + navTrackScript + `{{end}}` +
		`{{define "nav-middleclick-script"}}` + navMiddleClickScript + `{{end}}` +
		`{{define "frame-scroll-script"}}` + frameScrollScript + `{{end}}` +
		`{{define "nav-masonry-script"}}` + masonryScript + `{{end}}`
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

// MiddleClickHash 是中键行为脚本的 CSP 哈希；脚本对所有访客注入，
// 但仅在中键行为为 new/current 时出现（background 不注入脚本）。
func MiddleClickHash() string {
	sum := sha256.Sum256([]byte(navMiddleClickScript))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}

// FrameScrollHash 是框架键盘滚动委托脚本的 CSP 哈希；
// 脚本对所有访客注入，纯读取不含任何状态修改。
func FrameScrollHash() string {
	sum := sha256.Sum256([]byte(frameScrollScript))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}

// MasonryHash 是书签流瀑布补齐脚本的 CSP 哈希；脚本对所有访客注入，
// 仅在流内含统计卡片且非 sections 布局时出现，纯排版不含状态修改。
func MasonryHash() string {
	sum := sha256.Sum256([]byte(masonryScript))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}
