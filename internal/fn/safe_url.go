package fn

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

// IsSafeNavigationURL permits web/relative links and the application protocols
// supported by bookmark imports. It does not normalize or rewrite saved values.
// Keep executable/document schemes out even when links use the redirect helper.
func IsSafeNavigationURL(raw string) bool {
	if raw == "" || strings.Contains(raw, `\`) || strings.IndexFunc(raw, unicode.IsControl) >= 0 {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		return u.Hostname() != "" && u.Opaque == ""
	case "", "ftp", "ftps", "mailto", "tel", "ssh", "smb", "rdp", "vnc", "rtsp", "rtsps", "magnet", "steam", "obsidian", "chrome-extension":
		return true
	default:
		return false
	}
}

// defaultNavigationScheme is prepended to bare host-style destinations so
// saved bookmarks never degrade into document-relative links.
const defaultNavigationScheme = "http://"

// passthroughSchemes keeps explicit non-web destinations untouched by
// NormalizeNavigationURL, matching the schemes IsSafeNavigationURL accepts.
var passthroughSchemes = map[string]bool{
	"http": true, "https": true,
	"ftp": true, "ftps": true, "mailto": true, "tel": true,
	"ssh": true, "smb": true, "rdp": true, "vnc": true, "rtsp": true, "rtsps": true,
	"magnet": true, "steam": true, "obsidian": true, "chrome-extension": true,
}

var navigationHostPortPattern = regexp.MustCompile(`:\d+$`)

// NormalizeNavigationURL upgrades bare host-style destinations such as
// "nas.lab.com" or "192.168.1.1:8080" into absolute web URLs. Absolute URLs,
// document-relative paths, anchors, template placeholders, and explicit
// non-web schemes are returned unchanged; the result still requires
// IsSafeNavigationURL validation.
func NormalizeNavigationURL(raw string) string {
	if raw == "" || raw[0] == '/' || raw[0] == '#' || raw[0] == '{' {
		return raw
	}
	head := raw
	if i := strings.IndexAny(head, "/?#"); i >= 0 {
		head = head[:i]
	}
	if i := strings.IndexByte(head, ':'); i > 0 {
		if passthroughSchemes[strings.ToLower(head[:i])] || !navigationHostPortPattern.MatchString(head) {
			return raw
		}
		return defaultNavigationScheme + raw
	}
	if head != "localhost" && !strings.Contains(head, ".") {
		return raw
	}
	return defaultNavigationScheme + raw
}

// IsSafeImageURL only permits absolute HTTP(S) image resources. Other icon
// values are treated as bundled icon identifiers, never arbitrary HTML or data.
func IsSafeImageURL(raw string) bool {
	// Reject built-in icon names and non-web protocols before URL parsing. The
	// shared navigation validator then parses an actual image URL exactly once.
	httpPrefix, httpsPrefix := "http://", "https://"
	web := len(raw) >= len(httpPrefix) && strings.EqualFold(raw[:len(httpPrefix)], httpPrefix)
	web = web || len(raw) >= len(httpsPrefix) && strings.EqualFold(raw[:len(httpsPrefix)], httpsPrefix)
	return web && IsSafeNavigationURL(raw)
}
