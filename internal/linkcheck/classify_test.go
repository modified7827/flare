package linkcheck

import (
	"testing"

	"github.com/modified7827/flare/config/data"
)

// 分类矩阵：钉死各状态归桶，尤其空错误串不得误判（非 nil 接口陷阱）。
func TestClassify(t *testing.T) {
	cases := []struct {
		name string
		e    data.LinkCheckEntry
		url  string
		want string
	}{
		{"http200 no err", data.LinkCheckEntry{Code: 200}, "https://a.com", ClassOK},
		{"http200 empty err string", data.LinkCheckEntry{Code: 200, Err: ""}, "https://a.com", ClassOK},
		{"404", data.LinkCheckEntry{Code: 404}, "https://a.com", ClassDead},
		{"410", data.LinkCheckEntry{Code: 410}, "https://a.com", ClassDead},
		{"401 unknown", data.LinkCheckEntry{Code: 401}, "https://a.com", ClassUnknown},
		{"403 unknown", data.LinkCheckEntry{Code: 403}, "https://a.com", ClassUnknown},
		{"429 unknown", data.LinkCheckEntry{Code: 429}, "https://a.com", ClassUnknown},
		{"500 suspect", data.LinkCheckEntry{Code: 500}, "https://a.com", ClassSuspect},
		{"conn error suspect", data.LinkCheckEntry{Err: "dial tcp: no such host"}, "https://a.com", ClassSuspect},
		{"timeout suspect", data.LinkCheckEntry{Err: "context deadline exceeded"}, "https://a.com", ClassSuspect},
		{"intranet ip failure", data.LinkCheckEntry{Err: "timeout"}, "http://192.168.1.1/", ClassIntranet},
		{"intranet 404 stays intranet", data.LinkCheckEntry{Code: 404}, "http://192.168.1.1/", ClassIntranet},
		{"intranet ok", data.LinkCheckEntry{Code: 200}, "http://192.168.1.1/", ClassOK},
		{"zero entry excluded", data.LinkCheckEntry{}, "https://a.com", ClassOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Classify(tc.e, tc.url); got != tc.want {
				t.Errorf("Classify(%+v, %q) = %q, want %q", tc.e, tc.url, got, tc.want)
			}
		})
	}
}
