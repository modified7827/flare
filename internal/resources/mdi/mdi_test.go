package mdi

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/modified7827/flare/config/define"
)

func TestCheatSheetRelativeAssets(t *testing.T) {
	e := newIconTestRouter(t)
	page := define.RegularPages.Icons.Path
	redirect := requestIcon(e, http.MethodGet, page, "", "")
	if redirect.Code != http.StatusFound || redirect.Header().Get("Location") != page+"/" {
		t.Fatalf("expected directory redirect, got %d %q", redirect.Code, redirect.Header().Get("Location"))
	}
	index := requestIcon(e, http.MethodGet, page+"/", "", "")
	if index.Code != http.StatusOK {
		t.Fatalf("index status: %d", index.Code)
	}
	if !strings.Contains(index.Body.String(), `href="css/materialdesignicons.min.css"`) {
		t.Fatal("missing relative stylesheet link")
	}
	base, err := url.Parse("http://example.test" + redirect.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	for _, asset := range []string{"css/materialdesignicons.min.css", "fonts/materialdesignicons-webfont.woff2"} {
		reference, err := url.Parse(asset)
		if err != nil {
			t.Fatal(err)
		}
		response := requestIcon(e, http.MethodGet, base.ResolveReference(reference).String(), "", "")
		if response.Code != http.StatusOK || response.Body.Len() == 0 {
			t.Fatalf("asset %s: status %d, bytes %d", asset, response.Code, response.Body.Len())
		}
	}
}

func TestCheatSheetNamesRenderInFlare(t *testing.T) {
	newIconTestRouter(t)
	for _, name := range []string{"accessPoint", "accountBoxEditOutline", "account"} {
		t.Run(name, func(t *testing.T) {
			if GetIconByName(name) == _EMPTY_ICON {
				t.Fatalf("copied name %q did not render on the homepage", name)
			}
			if !strings.Contains(GetIconSVGByName(name), "<path") {
				t.Fatalf("copied name %q did not render an editor preview", name)
			}
		})
	}
}

func TestCheatSheetBundledVersion(t *testing.T) {
	const version = "7.4.47"
	index, err := MdiExampleAssets.ReadFile("mdi-cheat-sheets/index.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{`<span class="version">` + version + `</span>`, `icon.version === '` + version + `'`, `name:"account-box-edit-outline"`} {
		if !strings.Contains(string(index), marker) {
			t.Fatalf("cheat sheet missing current version marker: %s", marker)
		}
	}
	css, err := MdiExampleAssets.ReadFile("mdi-cheat-sheets/css/materialdesignicons.min.css")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(css), "?v="+version) || !strings.Contains(string(css), ".mdi-account-box-edit-outline::before") {
		t.Fatal("cheat sheet stylesheet does not match the current icon release")
	}
}

// newIconTestRouter isolates the package's startup state and registers the real routes.
func newIconTestRouter(t *testing.T) *fiber.App {
	t.Helper()
	if err := Init(); err != nil {
		t.Fatalf("initialize MDI resources: %v", err)
	}
	e := fiber.New(fiber.Config{CaseSensitive: true, StrictRouting: true})
	RegisterRouting(e)
	return e
}

// requestIcon exercises routing and error handling with an optional request header.
func requestIcon(e *fiber.App, method, url, header, value string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, url, nil)
	if header != "" {
		req.Header.Set(header, value)
	}
	rec := httptest.NewRecorder()
	response, err := e.Test(req)
	if err != nil {
		panic(err)
	}
	defer response.Body.Close()
	for key, values := range response.Header {
		rec.Header()[key] = values
	}
	rec.WriteHeader(response.StatusCode)
	if _, err := io.Copy(rec.Body, response.Body); err != nil {
		panic(err)
	}
	return rec
}

func TestGetIconByNameAlwaysInlineFollowsTextColor(t *testing.T) {
	newIconTestRouter(t)
	markup := GetIconByName("serverNetwork")
	if !strings.HasPrefix(markup, "<svg ") || !strings.HasSuffix(markup, "</svg>") {
		t.Fatalf("icon must be an inline SVG, got %q", markup)
	}
	if !strings.Contains(markup, "fill: var(--text-color);") {
		t.Fatalf("icon must follow the text color, got %q", markup)
	}
	if strings.Contains(markup, "<img") || strings.Contains(markup, "/assets/mdi/") {
		t.Fatalf("icon must not reference generated files, got %q", markup)
	}
	if again := GetIconByName("serverNetwork"); again != markup {
		t.Fatalf("repeated render changed: %q", again)
	}
	for _, name := range []string{"", "not-a-bundled-icon"} {
		if got := GetIconByName(name); got != "" {
			t.Errorf("invalid icon %q produced markup: %q", name, got)
		}
	}
}

// 生成文件机制已随调色板烧色一起移除，历史 /assets/mdi/*.svg 一律 404。
func TestGeneratedIconURLsAreGone(t *testing.T) {
	e := newIconTestRouter(t)
	rec := requestIcon(e, http.MethodGet, "/assets/mdi/pumpkin-servernetwork.svg", "", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("legacy generated icon URL must be gone, got %d", rec.Code)
	}
}

func TestGetIconByNameConcurrentRenders(t *testing.T) {
	newIconTestRouter(t)
	const workers = 32
	failures := make(chan error, workers)
	var workersDone sync.WaitGroup
	workersDone.Add(workers)
	for worker := range workers {
		go func() {
			defer workersDone.Done()
			name := "serverNetwork"
			if worker%2 != 0 {
				name = "servernetwork"
			}
			for range 8 {
				markup := GetIconByName(name)
				if !strings.HasPrefix(markup, "<svg ") || !strings.HasSuffix(markup, "</svg>") {
					failures <- fmt.Errorf("incomplete inline SVG: %q", markup)
					return
				}
			}
		}()
	}
	workersDone.Wait()
	close(failures)
	for err := range failures {
		t.Error(err)
	}
}

func TestIconNamesShareOneCanonicalCacheEntry(t *testing.T) {
	newIconTestRouter(t)
	first := GetIconByName("serverNetwork")
	for _, name := range []string{"servernetwork", "ServerNetwork", "SERVERNETWORK"} {
		if got := GetIconByName(name); got != first {
			t.Fatalf("name variant generated another resource: %s", name)
		}
	}
	iconCacheMu.RLock()
	entries := len(iconMarkupCache)
	iconCacheMu.RUnlock()
	if entries != 1 {
		t.Fatalf("canonical icon created %d cache entries", entries)
	}
}
