package dupcheck

import "testing"

// 归一化表测试：移植自参考实现的归一维度，逐条钉死行为。
func TestNormalizeURL(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"basic", "https://example.com/", "example.com/"},
		{"scheme equivalence", "http://example.com/", "example.com/"},
		{"www stripped", "https://www.example.com/", "example.com/"},
		{"host lowercase", "https://ExAmPLE.com/x", "example.com/x"},
		{"hash stripped", "https://example.com/page#section", "example.com/page"},
		{"trailing slashes", "https://example.com/a/b///", "example.com/a/b"},
		{"root keeps slash", "https://example.com", "example.com/"},
		{"tracking param removed", "https://example.com/?utm_source=tw", "example.com/"},
		{"tracking param case", "https://example.com/?UTM_SOURCE=tw", "example.com/"},
		{"fbclid removed", "https://example.com/p?fbclid=abc&id=3", "example.com/p?id=3"},
		{"content param kept", "https://example.com/p?id=3", "example.com/p?id=3"},
		{"param order sorted", "https://example.com/p?b=2&a=1", "example.com/p?a=1&b=2"},
		{"non-default port kept", "https://example.com:8080/", "example.com:8080/"},
		{"default https port stripped", "https://example.com:443/", "example.com/"},
		{"default http port stripped", "http://example.com:80/", "example.com/"},
		{"non-http scheme empty", "ftp://example.com/", ""},
		{"javascript empty", "javascript:alert(1)", ""},
		{"garbage empty", "not a url at all::", ""},
		{"path case preserved", "https://example.com/AbC", "example.com/AbC"},
		{"multi-value param kept", "https://example.com/p?t=1&t=2", "example.com/p?t=1&t=2"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := NormalizeURL(tc.in); got != tc.want {
				t.Errorf("NormalizeURL(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

// 等价性：同一条内容的不同收藏形态必须归一到同一 key。
func TestNormalizeURLEquivalence(t *testing.T) {
	a := NormalizeURL("http://www.example.com/page/?utm_campaign=x#frag")
	b := NormalizeURL("https://example.com/page")
	if a == "" || a != b {
		t.Errorf("等价形态未归一: %q vs %q", a, b)
	}
	// 内容参数不同不归一（保守——可能是不同页面）
	if NormalizeURL("https://youtube.com/watch?v=A") == NormalizeURL("https://youtube.com/watch?v=B") {
		t.Error("不同内容参数不应归一")
	}
}
