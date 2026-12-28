package favicon

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modified7827/flare/config/define"
	"github.com/modified7827/flare/config/model"
)

// fakeClock 可注入时钟，推进时间验证刷新/重试间隔。
type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time          { return c.t }
func (c *fakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

var testPNG = append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 64)...)

// newTestService 以临时目录和可控依赖构造实例。
func newTestService(t *testing.T, clock *fakeClock, fetch func(string) ([]byte, string, string, error)) *service {
	t.Helper()
	s := newService(filepath.Join(t.TempDir(), "favicons"), clock.now, func(time.Duration) {}, fetch)
	return s
}

func okFetch(body []byte, calls *[]string) func(string) ([]byte, string, string, error) {
	return func(origin string) ([]byte, string, string, error) {
		*calls = append(*calls, origin)
		return body, "image/png", ".png", nil
	}
}

func failFetch(calls *[]string) func(string) ([]byte, string, string, error) {
	return func(origin string) ([]byte, string, string, error) {
		*calls = append(*calls, origin)
		return nil, "", "", errors.New("fetch failed")
	}
}

func TestOriginOf(t *testing.T) {
	for raw, want := range map[string]string{
		"https://nas.local:8443/panel?x=1": "https://nas.local:8443",
		"http://NAS.local:8080/":           "http://nas.local:8080",
		"https://example.com:443/a":        "https://example.com",
		"http://example.com:80/a":          "http://example.com",
	} {
		if got, ok := originOf(raw); !ok || got != want {
			t.Fatalf("originOf(%q) = %q,%v, want %q", raw, got, ok, want)
		}
	}
	for _, raw := range []string{"ftp://host/x", "ssh://host", "mailto:a@b", "://bad", ""} {
		if _, ok := originOf(raw); ok {
			t.Fatalf("originOf(%q) should reject non-http", raw)
		}
	}
}

func TestLookupEmptyAndHit(t *testing.T) {
	clock := &fakeClock{t: time.Unix(1700000000, 0)}
	var calls []string
	s := newTestService(t, clock, okFetch(testPNG, &calls))
	if _, ok := s.lookup("https://nas.local/app"); ok {
		t.Fatal("empty store must miss")
	}
	s.fetchAndStore("https://nas.local")
	src, ok := s.lookup("https://nas.local/app")
	if !ok || !strings.HasPrefix(src, "/assets/favicons/"+originKey("https://nas.local")+"?v=") {
		t.Fatalf("lookup after fetch = %q,%v", src, ok)
	}
	if _, ok := s.lookup("ftp://nas.local/x"); ok {
		t.Fatal("non-http lookup must miss")
	}
}

func TestGenerationIncrements(t *testing.T) {
	clock := &fakeClock{t: time.Now()}
	var calls []string
	s := newTestService(t, clock, okFetch(testPNG, &calls))
	before := s.gen.Load()
	s.fetchAndStore("https://a.test")
	if s.gen.Load() != before+1 {
		t.Fatal("generation must increment after a new icon")
	}
	s.fetch = failFetch(&calls)
	s.fetchAndStore("https://fail.test")
	if s.gen.Load() != before+1 {
		t.Fatal("failed fetch must not change generation")
	}
}

func TestIndexPersistenceAndAtomicWrite(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "favicons")
	clock := &fakeClock{t: time.Now()}
	var calls []string
	s := newService(dir, clock.now, func(time.Duration) {}, okFetch(testPNG, &calls))
	s.fetchAndStore("https://nas.local")
	// 重启后（新实例同一目录）仍能命中。
	restarted := newService(dir, clock.now, func(time.Duration) {}, failFetch(&calls))
	if _, ok := restarted.lookup("https://nas.local"); !ok {
		t.Fatal("restarted service must load persisted index")
	}
	info, err := os.Stat(dir)
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("favicons dir mode = %v, err=%v", info.Mode(), err)
	}
	for _, name := range []string{"index.json", originKey("https://nas.local") + ".png"} {
		info, err = os.Stat(filepath.Join(dir, name))
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("%s mode = %v, err=%v", name, info.Mode(), err)
		}
	}
}

func TestSweepDedupAndOrdering(t *testing.T) {
	clock := &fakeClock{t: time.Now()}
	var calls []string
	s := newTestService(t, clock, okFetch(testPNG, &calls))
	s.policy = func() (bool, time.Duration, time.Duration) { return true, EffectiveIconRefresh(7), EffectiveIconRetry(24) }
	s.links = func() []string {
		return []string{"https://a.test/one", "https://a.test/two", "nas.test", "ftp://skip.test/x", "https://b.test"}
	}
	var slept []time.Duration
	s.sleep = func(d time.Duration) { slept = append(slept, d) }
	s.sweep()
	// a.test 两条去重、nas.test 归一化为 http、ftp 跳过，共抓 3 个 origin。
	if len(calls) != 3 || calls[0] != "https://a.test" || calls[1] != "http://nas.test" || calls[2] != "https://b.test" {
		t.Fatalf("dedup fetch order wrong: %v", calls)
	}
	if len(slept) != 2 {
		t.Fatalf("expected 2 gaps between 3 requests, got %v", slept)
	}
}

func TestRefreshAndRetryIntervals(t *testing.T) {
	clock := &fakeClock{t: time.Now()}
	var calls []string
	s := newTestService(t, clock, okFetch(testPNG, &calls))
	refresh, retry := time.Hour, time.Minute
	s.policy = func() (bool, time.Duration, time.Duration) { return true, refresh, retry }
	s.links = func() []string { return []string{"https://a.test"} }
	s.sweep()
	if len(calls) != 1 {
		t.Fatalf("first fetch missing: %v", calls)
	}
	// 未到刷新周期不重抓。
	clock.advance(refresh - time.Second)
	s.sweep()
	if len(calls) != 1 {
		t.Fatal("refreshed too early")
	}
	// 过了刷新周期重抓；刷新失败保留旧图标只更新 lastAttempt。
	clock.advance(2 * time.Second)
	s.fetch = failFetch(&calls)
	s.sweep()
	if len(calls) != 2 {
		t.Fatalf("stale icon not refreshed: %v", calls)
	}
	if _, ok := s.lookup("https://a.test"); !ok {
		t.Fatal("failed refresh must keep the previous icon")
	}
	rec := s.recordByKey(originKey("https://a.test"))
	if rec == nil || rec.Failed || !rec.LastAttempt.Equal(clock.now()) {
		t.Fatalf("refresh failure must only update lastAttempt: %+v", rec)
	}
	// 全新抓取失败：未到重试间隔不重试。
	clock2 := &fakeClock{t: clock.t}
	var calls2 []string
	s2 := newTestService(t, clock2, failFetch(&calls2))
	s2.policy = func() (bool, time.Duration, time.Duration) { return true, refresh, retry }
	s2.links = func() []string { return []string{"https://b.test"} }
	s2.sweep()
	clock2.advance(retry - time.Second)
	s2.sweep()
	if len(calls2) != 1 {
		t.Fatalf("retry happened too early: %v", calls2)
	}
	clock2.advance(2 * time.Second)
	s2.sweep()
	if len(calls2) != 2 {
		t.Fatalf("retry did not happen after interval: %v", calls2)
	}
}

func TestSweepDisabled(t *testing.T) {
	clock := &fakeClock{t: time.Now()}
	var calls []string
	s := newTestService(t, clock, okFetch(testPNG, &calls))
	s.policy = func() (bool, time.Duration, time.Duration) { return false, 0, 0 }
	s.links = func() []string { return []string{"https://a.test"} }
	s.sweep()
	if len(calls) != 0 {
		t.Fatal("disabled policy must not fetch")
	}
}

func TestCollectLinksFilters(t *testing.T) {
	got := collectLinks(model.Bookmarks{Items: []model.Bookmark{
		{Name: "open", URL: "https://a.test"},
		{Name: "private", URL: "https://private.test", Private: true},
		{Name: "explicit", URL: "https://icon.test", Icon: "mdi:test"},
	}}, model.Bookmarks{Items: []model.Bookmark{
		{Name: "app", URL: "http://app.test"},
	}})
	if len(got) != 2 || got[0] != "https://a.test" || got[1] != "http://app.test" {
		t.Fatalf("collectLinks = %v", got)
	}
}

func TestPolicyEnabled(t *testing.T) {
	opts := model.Application{IconMode: "FILLING"}
	if !policyEnabled(false, opts, nil) {
		t.Fatal("FILLING online must be enabled")
	}
	if policyEnabled(true, opts, nil) {
		t.Fatal("offline must be disabled")
	}
	if policyEnabled(false, model.Application{IconMode: "DEFAULT"}, nil) {
		t.Fatal("DEFAULT mode must be disabled")
	}
	if policyEnabled(false, opts, errors.New("config missing")) {
		t.Fatal("read error must be disabled")
	}
}

func TestEffectiveIntervals(t *testing.T) {
	if EffectiveIconRefresh(0) != 7*24*time.Hour || EffectiveIconRefresh(91) != 7*24*time.Hour || EffectiveIconRefresh(3) != 72*time.Hour {
		t.Fatal("refresh clamp wrong")
	}
	if EffectiveIconRetry(0) != 24*time.Hour || EffectiveIconRetry(721) != 24*time.Hour || EffectiveIconRetry(2) != 2*time.Hour {
		t.Fatal("retry clamp wrong")
	}
}

func TestScanAllIgnoresTimeGates(t *testing.T) {
	clock := &fakeClock{t: time.Now()}
	var calls []string
	s := newTestService(t, clock, okFetch(testPNG, &calls))
	s.links = func() []string { return []string{"https://a.test", "https://b.test"} }
	var slept []time.Duration
	s.sleep = func(d time.Duration) { slept = append(slept, d) }
	s.scan(scanDue(time.Hour, time.Minute))
	if len(calls) != 2 {
		t.Fatalf("initial fetch missing: %v", calls)
	}
	// 刷新周期内的定时门控扫描不再重抓。
	s.scan(scanDue(time.Hour, time.Minute))
	if len(calls) != 2 {
		t.Fatalf("gated scan must not refetch within refresh interval: %v", calls)
	}
	// 全部模式忽略时间门控，刚抓过的记录也重抓，且保持串行间隔。
	slept = nil
	s.scan(scanAll)
	if len(calls) != 4 {
		t.Fatalf("scanAll must ignore time gates: %v", calls)
	}
	if len(slept) != 1 || slept[0] != s.interval {
		t.Fatalf("scanAll must keep the serial interval: %v", slept)
	}
}

func TestScanMissingOnlySelective(t *testing.T) {
	clock := &fakeClock{t: time.Now()}
	var calls []string
	s := newTestService(t, clock, okFetch(testPNG, &calls))
	// a.test 新鲜成功记录；b.test 上次失败记录。
	s.fetchAndStore("https://a.test")
	s.fetch = failFetch(&calls)
	s.fetchAndStore("https://b.test")
	calls = nil
	s.fetch = okFetch(testPNG, &calls)
	// 缺失模式：只抓无记录（c.test）或上次失败（b.test）的 origin，
	// 不动新鲜成功记录（a.test），无视重试间隔门控。
	s.links = func() []string { return []string{"https://a.test", "https://b.test", "https://c.test"} }
	s.scan(scanMissingOnly)
	if len(calls) != 2 || calls[0] != "https://b.test" || calls[1] != "https://c.test" {
		t.Fatalf("scanMissingOnly must only fetch missing/failed origins: %v", calls)
	}
	// 对照：全部模式连新鲜成功记录也重抓。
	calls = nil
	s.scan(scanAll)
	if len(calls) != 3 {
		t.Fatalf("scanAll must refetch fresh records too: %v", calls)
	}
}

// blockingFetch 返回可控制节奏的抓取函数：首次进入时关闭 entered，放行前阻塞在 release。
func blockingFetch(entered chan<- struct{}, release <-chan struct{}, once *sync.Once) func(string) ([]byte, string, string, error) {
	return func(origin string) ([]byte, string, string, error) {
		once.Do(func() { close(entered) })
		<-release
		return testPNG, "image/png", ".png", nil
	}
}

func waitScanReleased(t *testing.T, s *service) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for s.scanning.Load() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if s.scanning.Load() {
		t.Fatal("scan flag must be released after scan completes")
	}
}

func TestRequestManualSingleFlight(t *testing.T) {
	clock := &fakeClock{t: time.Now()}
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	s := newTestService(t, clock, blockingFetch(entered, release, &once))
	s.links = func() []string { return []string{"https://a.test"} }
	started, wait := s.requestManual(true)
	if !started || wait != 0 {
		t.Fatalf("first manual refresh must start: started=%v wait=%v", started, wait)
	}
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("scan did not start fetching")
	}
	// all 扫描进行中：共享冷却已在首次触发时记录，missing 必因冷却拒绝（wait>0）。
	// 单飞互斥本身由 TestSweepAndRefreshMutualExclusion 覆盖（定时扫描不记冷却）。
	started, wait = s.requestManual(false)
	if started || wait <= 0 {
		t.Fatalf("other scope during scan must be rejected by shared cooldown: started=%v wait=%v", started, wait)
	}
	close(release)
	waitScanReleased(t, s)
}

func TestManualCooldownAndClockAdvance(t *testing.T) {
	clock := &fakeClock{t: time.Now()}
	var calls []string
	s := newTestService(t, clock, okFetch(testPNG, &calls))
	s.links = func() []string { return nil }
	started, wait := s.requestManual(true)
	if !started || wait != 0 {
		t.Fatalf("first trigger must start: started=%v wait=%v", started, wait)
	}
	waitScanReleased(t, s)
	// 冷却内第二次触发：started=false 且剩余时间接近 30 分钟。
	started, wait = s.requestManual(true)
	if started {
		t.Fatal("second trigger within cooldown must be rejected")
	}
	if wait <= 29*time.Minute || wait > 30*time.Minute {
		t.Fatalf("cooldown remaining should be just under 30min: %v", wait)
	}
	// 推进 29 分钟仍在冷却。
	clock.advance(29 * time.Minute)
	if started, _ = s.requestManual(true); started {
		t.Fatal("trigger at minute 29 must still be cooling down")
	}
	// 推进到 31 分钟后可再触发。
	clock.advance(2 * time.Minute)
	waitScanReleased(t, s)
	started, wait = s.requestManual(true)
	if !started || wait != 0 {
		t.Fatalf("trigger after cooldown must start: started=%v wait=%v", started, wait)
	}
	waitScanReleased(t, s)
}

func TestManualCooldownsShared(t *testing.T) {
	clock := &fakeClock{t: time.Now()}
	var calls []string
	s := newTestService(t, clock, okFetch(testPNG, &calls))
	s.links = func() []string { return nil }
	started, _ := s.requestManual(true)
	if !started {
		t.Fatal("all trigger must start")
	}
	waitScanReleased(t, s)
	// 共享冷却：只点了 all，missing 也必须在冷却中且两值相等。
	all, missing := s.manualCooldowns()
	if all <= 0 {
		t.Fatal("all cooldown must be active after its trigger")
	}
	if missing != all {
		t.Fatalf("shared cooldown must report equal remaining: all=%v missing=%v", all, missing)
	}
	// all 冷却中 missing 同样被拒绝。
	started, wait := s.requestManual(false)
	if started || wait <= 0 {
		t.Fatalf("missing trigger during shared cooldown must be rejected: started=%v wait=%v", started, wait)
	}
	// 冷却结束后任一按钮可再触发。
	clock.advance(31 * time.Minute)
	started, _ = s.requestManual(false)
	if !started {
		t.Fatal("missing trigger after cooldown must start")
	}
	waitScanReleased(t, s)
}

func TestSweepAndRefreshMutualExclusion(t *testing.T) {
	clock := &fakeClock{t: time.Now()}
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	s := newTestService(t, clock, blockingFetch(entered, release, &once))
	s.policy = func() (bool, time.Duration, time.Duration) { return true, time.Hour, time.Minute }
	s.links = func() []string { return []string{"https://a.test"} }
	swept := make(chan struct{})
	go func() {
		s.sweep()
		close(swept)
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("sweep did not start fetching")
	}
	// 定时扫描进行中：手动刷新被拒绝（无冷却记录，拒绝原因是单飞）。
	started, wait := s.requestManual(true)
	if started || wait != 0 {
		t.Fatalf("manual refresh during sweep must be rejected as running: started=%v wait=%v", started, wait)
	}
	close(release)
	select {
	case <-swept:
	case <-time.After(2 * time.Second):
		t.Fatal("sweep did not finish")
	}
}

func TestSweepSkippedWhileScanning(t *testing.T) {
	clock := &fakeClock{t: time.Now()}
	var calls []string
	s := newTestService(t, clock, okFetch(testPNG, &calls))
	s.policy = func() (bool, time.Duration, time.Duration) { return true, time.Hour, time.Minute }
	s.links = func() []string { return []string{"https://a.test"} }
	// 扫描单飞标志被占用（手动刷新进行中）时，定时 sweep 直接跳过且不抓取。
	s.scanning.Store(true)
	s.sweep()
	if len(calls) != 0 {
		t.Fatalf("sweep during another scan must skip without fetching: %v", calls)
	}
	s.scanning.Store(false)
	s.sweep()
	if len(calls) != 1 {
		t.Fatalf("sweep after scan release must fetch: %v", calls)
	}
}

func TestRequestRefreshOfflineRejected(t *testing.T) {
	original := define.AppFlags
	defer func() { define.AppFlags = original }()
	define.AppFlags.EnableOfflineMode = true
	for name, request := range map[string]func() (bool, string){"all": RequestRefreshAll, "missing": RequestFetchMissing} {
		started, reason := request()
		if started {
			t.Fatalf("%s: offline mode must reject refresh", name)
		}
		if !strings.Contains(reason, "离线") {
			t.Fatalf("%s: reason should explain offline rejection: %q", name, reason)
		}
	}
}

// 冷却提示的分钟数拼接在包级入口完成；用替换后的 defaultService 验证，
// 避免污染真实存储与cwd书签文件。
func TestRequestManualCooldownReason(t *testing.T) {
	originalService := defaultService
	defer func() { defaultService = originalService }()
	originalFlags := define.AppFlags
	defer func() { define.AppFlags = originalFlags }()
	define.AppFlags.EnableOfflineMode = false
	clock := &fakeClock{t: time.Now()}
	var calls []string
	defaultService = newTestService(t, clock, okFetch(testPNG, &calls))
	defaultService.links = func() []string { return nil }
	started, _ := RequestRefreshAll()
	if !started {
		t.Fatal("first refresh-all must start")
	}
	waitScanReleased(t, defaultService)
	// 冷却内第二次触发：started=false，reason 含向上取整的剩余分钟数。
	started, reason := RequestRefreshAll()
	if started {
		t.Fatal("second refresh-all within cooldown must be rejected")
	}
	if !strings.Contains(reason, "30 分钟") {
		t.Fatalf("cooldown reason should carry remaining minutes: %q", reason)
	}
	// 共享冷却：refresh-all 冷却中 fetch-missing 同样被拒绝，reason 也是冷却。
	started, reason = RequestFetchMissing()
	if started {
		t.Fatal("fetch-missing during shared cooldown must be rejected")
	}
	if !strings.Contains(reason, "分钟") {
		t.Fatalf("shared cooldown reason should carry remaining minutes: %q", reason)
	}
	// 冷却结束后 fetch-missing 可触发。
	clock.advance(31 * time.Minute)
	started, _ = RequestFetchMissing()
	if !started {
		t.Fatal("fetch-missing after cooldown must start")
	}
	waitScanReleased(t, defaultService)
}

func TestStatsCounts(t *testing.T) {
	clock := &fakeClock{t: time.Now()}
	var calls []string
	s := newTestService(t, clock, okFetch(testPNG, &calls))
	if cached, failed := s.stats(); cached != 0 || failed != 0 {
		t.Fatalf("empty store stats = %d,%d", cached, failed)
	}
	s.fetchAndStore("https://a.test")
	s.fetchAndStore("https://b.test")
	s.fetch = failFetch(&calls)
	s.fetchAndStore("https://c.test")
	if cached, failed := s.stats(); cached != 2 || failed != 1 {
		t.Fatalf("stats = %d,%d, want 2,1", cached, failed)
	}
	// 成功过的站点刷新失败仍保留旧图标，继续计入 cached。
	s.fetchAndStore("https://a.test")
	if cached, failed := s.stats(); cached != 2 || failed != 1 {
		t.Fatalf("stats after failed refresh = %d,%d, want 2,1", cached, failed)
	}
}
