package favicon

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fetchServer 模拟站点：page HTML 与各图标路径由 handlers 提供，默认 404。
func fetchServer(t *testing.T, handlers map[string]func(http.ResponseWriter, *http.Request)) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if handler, ok := handlers[r.URL.Path]; ok {
			handler(w, r)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(server.Close)
	return server
}

func writeBody(w http.ResponseWriter, contentType string, body []byte) {
	w.Header().Set("Content-Type", contentType)
	_, _ = w.Write(body)
}

func TestFetchPrefersAppleTouchIcon(t *testing.T) {
	var got []string
	server := fetchServer(t, map[string]func(http.ResponseWriter, *http.Request){
		"/": func(w http.ResponseWriter, _ *http.Request) {
			writeBody(w, "text/html", []byte(`<html><head>
				<link rel="icon" sizes="32x32" href="/icon32.png">
				<link rel="apple-touch-icon" href="/apple.png">
				<link rel="icon" href="/icon.png">
			</head></html>`))
		},
		"/apple.png": func(w http.ResponseWriter, _ *http.Request) { got = append(got, "apple"); writeBody(w, "image/png", testPNG) },
		"/icon32.png": func(w http.ResponseWriter, _ *http.Request) { got = append(got, "icon32"); writeBody(w, "image/png", testPNG) },
		"/icon.png":  func(w http.ResponseWriter, _ *http.Request) { got = append(got, "icon"); writeBody(w, "image/png", testPNG) },
	})
	_, _, ext, err := fetchOrigin(server.URL)
	if err != nil || ext != ".png" || len(got) != 1 || got[0] != "apple" {
		t.Fatalf("apple-touch-icon must win: got=%v ext=%q err=%v", got, ext, err)
	}
}

func TestFetchSizedIconBeatsPlainIcon(t *testing.T) {
	var got []string
	server := fetchServer(t, map[string]func(http.ResponseWriter, *http.Request){
		"/": func(w http.ResponseWriter, _ *http.Request) {
			writeBody(w, "text/html", []byte(`<html><head>
				<link rel="icon" href="/plain.png">
				<link rel="icon" sizes="192x192" href="/big.png">
				<link rel="icon" sizes="16x16" href="/small.png">
			</head></html>`))
		},
		"/plain.png": func(w http.ResponseWriter, _ *http.Request) { got = append(got, "plain"); writeBody(w, "image/png", testPNG) },
		"/big.png":   func(w http.ResponseWriter, _ *http.Request) { got = append(got, "big"); writeBody(w, "image/png", testPNG) },
		"/small.png": func(w http.ResponseWriter, _ *http.Request) { got = append(got, "small"); writeBody(w, "image/png", testPNG) },
	})
	if _, _, _, err := fetchOrigin(server.URL); err != nil || len(got) != 1 || got[0] != "big" {
		t.Fatalf("largest sized icon must win: got=%v err=%v", got, err)
	}
}

func TestFetchRelativeHrefResolvesAgainstPageURL(t *testing.T) {
	var got string
	server := fetchServer(t, map[string]func(http.ResponseWriter, *http.Request){
		"/": func(w http.ResponseWriter, _ *http.Request) {
			writeBody(w, "text/html", []byte(`<html><head><link rel="icon" href="assets/icons/site.png"></head></html>`))
		},
		"/assets/icons/site.png": func(w http.ResponseWriter, _ *http.Request) { got = "hit"; writeBody(w, "image/png", testPNG) },
	})
	if _, _, _, err := fetchOrigin(server.URL); err != nil || got != "hit" {
		t.Fatalf("relative icon href must resolve: got=%q err=%v", got, err)
	}
}

func TestFetchFallsBackToFaviconIco(t *testing.T) {
	var got string
	server := fetchServer(t, map[string]func(http.ResponseWriter, *http.Request){
		"/":            func(w http.ResponseWriter, _ *http.Request) { writeBody(w, "text/html", []byte(`<html><head></head></html>`)) },
		"/favicon.ico": func(w http.ResponseWriter, _ *http.Request) { got = "ico"; writeBody(w, "image/vnd.microsoft.icon", append([]byte{0, 0, 1, 0}, testPNG...)) },
	})
	body, contentType, ext, err := fetchOrigin(server.URL)
	if err != nil || got != "ico" || ext != ".ico" || len(body) == 0 || contentType != "image/vnd.microsoft.icon" {
		t.Fatalf("favicon.ico fallback failed: got=%q ext=%q ct=%q err=%v", got, ext, contentType, err)
	}
}

func TestFetchRejectsOversizedImage(t *testing.T) {
	big := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, maxImageBytes)...)
	server := fetchServer(t, map[string]func(http.ResponseWriter, *http.Request){
		"/":            func(w http.ResponseWriter, _ *http.Request) { writeBody(w, "text/html", []byte(`<html><head></head></html>`)) },
		"/favicon.ico": func(w http.ResponseWriter, _ *http.Request) { writeBody(w, "image/png", big) },
	})
	if _, _, _, err := fetchOrigin(server.URL); err == nil {
		t.Fatal("oversized icon must fail")
	}
}

func TestFetchRejectsNonImage(t *testing.T) {
	server := fetchServer(t, map[string]func(http.ResponseWriter, *http.Request){
		"/":            func(w http.ResponseWriter, _ *http.Request) { writeBody(w, "text/html", []byte(`<html><head></head></html>`)) },
		"/favicon.ico": func(w http.ResponseWriter, _ *http.Request) { writeBody(w, "text/html", []byte("<html>not an image</html>")) },
	})
	if _, _, _, err := fetchOrigin(server.URL); err == nil {
		t.Fatal("text/html icon must fail")
	}
}

func TestFetchAcceptsSVG(t *testing.T) {
	server := fetchServer(t, map[string]func(http.ResponseWriter, *http.Request){
		"/":            func(w http.ResponseWriter, _ *http.Request) { writeBody(w, "text/html", []byte(`<html><head></head></html>`)) },
		"/favicon.ico": func(w http.ResponseWriter, _ *http.Request) { writeBody(w, "image/svg+xml", []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"/>`)) },
	})
	_, contentType, ext, err := fetchOrigin(server.URL)
	if err != nil || contentType != "image/svg+xml" || ext != ".svg" {
		t.Fatalf("svg icon rejected: ct=%q ext=%q err=%v", contentType, ext, err)
	}
}

func TestFetchFollowsHTTPRedirectOnly(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			writeBody(w, "text/html", []byte(`<html><head><link rel="icon" href="/go"></head></html>`))
		case "/go":
			http.Redirect(w, r, "/icon.png", http.StatusFound)
		case "/icon.png":
			writeBody(w, "image/png", testPNG)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	if _, _, _, err := fetchOrigin(server.URL); err != nil {
		t.Fatalf("same-host redirect should work: %v", err)
	}
	// 跳转到非 http 协议必须被拒绝。
	server2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			w.Header().Set("Location", "javascript:alert(1)")
			w.WriteHeader(http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server2.Close()
	if _, _, _, err := fetchImage(server2.URL + "/"); err == nil || !strings.Contains(err.Error(), "redirect") {
		t.Fatalf("non-http redirect must fail: %v", err)
	}
}
