package home

import (
	"html"
	"strings"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/internal/favicon"
	"github.com/modified7827/flare/internal/fn"
	"github.com/modified7827/flare/internal/resources/mdi"
	"net/url"
)

// navigationHref validates the original destination before hiding it behind the
// compatibility redirect. Encoding must never turn an executable URL into a link.
func navigationHref(raw string, encoded bool, requestInfo ...*fn.DynamicURL) string {
	raw = fn.NormalizeNavigationURL(raw)
	if !fn.IsSafeNavigationURL(raw) {
		return "#"
	}
	const extensionScheme = "chrome-extension:"
	extension := len(raw) >= len(extensionScheme) && strings.EqualFold(raw[:len(extensionScheme)], extensionScheme)
	if encoded || extension {
		info := firstRequestInfo(requestInfo)
		id := data.OpaqueNavigationHandle(raw, func(template string) bool { return fn.ParseDynamicUrlWith(template, info) == raw })
		if id != "" {
			link := "/redir/url?id=" + id
			if info != nil {
				link += "&from=" + url.QueryEscape(strings.TrimPrefix(info.Href, info.Origin))
			}
			return link
		}
		return fn.EncodedNavigationURL(raw, info)
	}
	return raw
}

// navigationIcon returns markup only from the trusted bundled SVG renderer or a
// validated and attribute-escaped image URL. Names/descriptions remain plain text.
// 图标名无效或条目未配置图标时统一回退为首字母圆形占位，保持书签行纵向对齐。
func navigationIcon(name, icon, destination, mode string, private ...bool) string {
	if fn.IsSafeImageURL(icon) {
		return `<img referrerpolicy="no-referrer" src="` + html.EscapeString(icon) + `"/>`
	}
	if icon != "" {
		if markup := mdi.GetIconByName(icon); markup != "" {
			return markup
		}
		// 图标名拼错或库中不存在时不直接留白，落到下方的字母兜底。
	}
	if mode == "FILLING" {
		if len(private) == 0 || !private[0] {
			if src, ok := favicon.Lookup(fn.NormalizeNavigationURL(destination)); ok {
				return `<img referrerpolicy="no-referrer" src="` + html.EscapeString(src) + `"/>`
			}
		}
	}
	// 无可用图标时统一回退首字母圆形占位，保证书签行/应用格纵向对齐不塌位。
	if letter := fallbackLetter(name); letter != "" {
		return `<span class="favicon-fallback" aria-hidden="true">` + letter + `</span>`
	}
	return ""
}

// fallbackLetter 取名称首个字符的大写形式作为圆形占位内容；空名返回空串。
// 多字节字符（如中文）取第一个完整 rune。
func fallbackLetter(name string) string {
	for _, r := range name {
		if r == ' ' || r == '	' {
			continue
		}
		return html.EscapeString(strings.ToUpper(string(r)))
	}
	return ""
}
