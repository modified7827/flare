package favicon

import (
	"io"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	fiber "github.com/gofiber/fiber/v3"
)

// TestIconRoute 提供接口：合法 key 返回存储图片与安全响应头，非法 key 404。
func TestIconRoute(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "favicons")
	clock := &fakeClock{t: time.Unix(1700000000, 0)}
	var calls []string
	s := newService(dir, clock.now, func(time.Duration) {}, okFetch(testPNG, &calls))
	s.fetchAndStore("https://nas.local")

	old := defaultService
	defaultService = s
	defer func() { defaultService = old }()

	app := fiber.New()
	RegisterRoutes(app)

	key := originKey("https://nas.local")
	response, err := app.Test(httptestRequest(http.MethodGet, "/assets/favicons/"+key))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK || len(body) == 0 {
		t.Fatalf("icon response = %d len=%d", response.StatusCode, len(body))
	}
	for header, want := range map[string]string{
		"Content-Type":           "image/png",
		"X-Content-Type-Options": "nosniff",
		"Cache-Control":          "public, max-age=86400",
	} {
		if got := response.Header.Get(header); got != want {
			t.Fatalf("%s = %q, want %q", header, got, want)
		}
	}
	if csp := response.Header.Get("Content-Security-Policy"); csp != "default-src 'none'; style-src 'unsafe-inline'; sandbox" {
		t.Fatalf("CSP = %q", csp)
	}

	for _, path := range []string{"/assets/favicons/nothex..", "/assets/favicons/0123", "/assets/favicons/" + key[:15] + "g"} {
		response, err := app.Test(httptestRequest(http.MethodGet, path))
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != http.StatusNotFound {
			t.Fatalf("%s = %d, want 404", path, response.StatusCode)
		}
	}
}

// httptestRequest 构造最小请求；fiber 的 app.Test 接受 *http.Request。
func httptestRequest(method, target string) *http.Request {
	request, err := http.NewRequest(method, "http://flare.test"+target, nil)
	if err != nil {
		panic(err)
	}
	return request
}
