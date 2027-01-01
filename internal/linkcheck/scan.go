package linkcheck

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/modified7827/flare/config/data"
)

// 扫描编排：并发检查 + 增量缓存跳过 + 进度状态。
// 同一时刻只允许一场扫描；结果按批落盘，进程中途退出最多损失一个批次。

const (
	workers        = 8
	checkpointSize = 25 // 每完成 N 条落盘一次
)

// Target 是一个待检查条目。Index 是条目在集合内的下标——
// 同 URL 重复条目的删除身份必须靠它区分，禁止按 URL 删除。
type Target struct {
	Collection   string
	Name         string
	URL          string
	Index        int
	CategoryName string
}

// State 是页面可见的扫描进度快照。
type State struct {
	Running   bool
	StartedAt int64
	DoneAt    int64
	Total     int
	Done      int
	Skipped   int // 增量缓存命中或不可检查而跳过的数量
}

var (
	scanMu   sync.Mutex
	state    State
	cancelCh chan struct{}
)

// Status 返回当前扫描进度。
func Status() State {
	scanMu.Lock()
	defer scanMu.Unlock()
	return state
}

// CollectTargets 汇总两个集合的全部条目（含私有项——扫描是管理员动作）。
func CollectTargets() ([]Target, error) {
	apps, bookmarks, err := data.LoadNavigationViews(true, true, true, false)
	if err != nil {
		return nil, err
	}
	var out []Target
	for i, b := range apps.Copy().Items {
		out = append(out, Target{Collection: "apps", Name: b.Name, URL: b.URL, Index: i})
	}
	bm := bookmarks.Copy()
	catNames := make(map[string]string, len(bm.Categories))
	for _, cat := range bm.Categories {
		catNames[cat.ID] = cat.Name
	}
	for i, b := range bm.Items {
		out = append(out, Target{Collection: "bookmarks", Name: b.Name, URL: b.URL, Index: i, CategoryName: catNames[b.Category]})
	}
	return out, nil
}

// Duplicates 返回当前数据中 URL 重复的条目分组（键=规范化 URL）。
// 规范化：协议与主机小写、去尾部斜杠；不参与 HTTP 检查，实时计算。
func Duplicates() map[string][]Target {
	targets, err := CollectTargets()
	if err != nil {
		return nil
	}
	groups := make(map[string][]Target)
	for _, t := range targets {
		key := normalizeURL(t.URL)
		if key == "" {
			continue
		}
		groups[key] = append(groups[key], t)
	}
	for k, g := range groups {
		if len(g) < 2 {
			delete(groups, k)
		}
	}
	return groups
}

func normalizeURL(raw string) string {
	if raw == "" {
		return ""
	}
	u := raw
	for len(u) > 1 && u[len(u)-1] == '/' {
		u = u[:len(u)-1]
	}
	return u
}

// Start 启动后台扫描；已有扫描进行中时返回 false。
// force=false 时跳过 TTL 内已查过的 URL（增量）。
func Start(targets []Target, force bool) bool {
	scanMu.Lock()
	if state.Running {
		scanMu.Unlock()
		return false
	}
	state = State{Running: true, StartedAt: time.Now().Unix()}
	cancelCh = make(chan struct{})
	ch := cancelCh
	scanMu.Unlock()

	go run(targets, force, ch)
	return true
}

// Cancel 取消进行中的扫描：停止派发新任务，在途检查自然结束后收尾。
// 无扫描进行中时无操作。
func Cancel() {
	scanMu.Lock()
	defer scanMu.Unlock()
	if state.Running && cancelCh != nil {
		select {
		case <-cancelCh:
		default:
			close(cancelCh)
		}
	}
}

func run(targets []Target, force bool, cancel <-chan struct{}) {
	cache := data.LinkCheckCache()
	fresh := int64(data.LinkCheckCacheTTL)
	now := time.Now().Unix()

	// 按 URL 去重：同一 URL 只查一次，结果对所有出现位置生效。
	type work struct {
		url string
	}
	var queue []work
	seen := make(map[string]bool)
	skipped := 0
	for _, t := range targets {
		u := t.URL
		if seen[u] || !Checkable(u) {
			if !seen[u] && u != "" && !Checkable(u) {
				skipped++
			}
			seen[u] = true
			continue
		}
		seen[u] = true
		if !force {
			if e, ok := cache[u]; ok && now-e.At < fresh {
				skipped++
				continue
			}
		}
		queue = append(queue, work{url: u})
	}

	scanMu.Lock()
	state.Total = len(queue)
	state.Skipped = skipped
	scanMu.Unlock()

	jobs := make(chan work)
	batch := make(map[string]data.LinkCheckEntry)
	var batchMu sync.Mutex
	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for w := range jobs {
				code, err := Check(context.Background(), w.url)
				entry := data.LinkCheckEntry{Code: code, At: time.Now().Unix(), Dead: Dead(code, err)}
				if err != nil {
					entry.Err = err.Error()
				}
				batchMu.Lock()
				batch[w.url] = entry
				done := len(batch)
				batchMu.Unlock()
				scanMu.Lock()
				state.Done++
				scanMu.Unlock()
				if done >= checkpointSize {
					batchMu.Lock()
					toSave := batch
					batch = make(map[string]data.LinkCheckEntry)
					batchMu.Unlock()
					data.SaveLinkCheckResults(toSave)
				}
			}
		}()
	}
	feeding := true
	for _, w := range queue {
		if !feeding {
			break
		}
		select {
		case <-cancel:
			feeding = false
		case jobs <- w:
		}
	}
	close(jobs)
	wg.Wait()

	batchMu.Lock()
	if len(batch) > 0 {
		data.SaveLinkCheckResults(batch)
	}
	batchMu.Unlock()

	scanMu.Lock()
	state.Running = false
	state.DoneAt = time.Now().Unix()
	scanMu.Unlock()
}

// DeadItems 把缓存中标记死链的 URL 与当前条目联接，返回展示行。
// 内网地址服务端不可达不算死链（容器/跨网段部署下是误报），
// 单独走 IntranetItems 交浏览器侧复核。
func DeadItems() []Target {
	return deadJoined(func(u string) bool { return !IsIntranet(u) })
}

// IntranetItems 返回检查失败但指向内网目标的条目——服务端不可达
// 不代表真死链，页面单独列出由浏览器侧复核。
func IntranetItems() []Target {
	return deadJoined(IsIntranet)
}

func deadJoined(keep func(string) bool) []Target {
	cache := data.LinkCheckCache()
	targets, err := CollectTargets()
	if err != nil {
		return nil
	}
	var out []Target
	for _, t := range targets {
		if e, ok := cache[t.URL]; ok && e.Dead && keep(t.URL) {
			out = append(out, t)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].URL < out[j].URL })
	return out
}

// CacheEntryInfo 供页面展示状态码/错误与检查时间。
func CacheEntryInfo(url string) (data.LinkCheckEntry, bool) {
	e, ok := data.LinkCheckCache()[url]
	return e, ok
}

// ItemCount 返回当前条目总数与其中可检查 URL 数（页面摘要）。
func ItemCount() (total, checkable int) {
	targets, err := CollectTargets()
	if err != nil {
		return 0, 0
	}
	seen := make(map[string]bool)
	for _, t := range targets {
		total++
		if Checkable(t.URL) && !seen[t.URL] {
			seen[t.URL] = true
			checkable++
		}
	}
	return total, checkable
}

// UncheckedCount 返回可检查但尚无缓存结果的 URL 数。
func UncheckedCount() int {
	cache := data.LinkCheckCache()
	targets, err := CollectTargets()
	if err != nil {
		return 0
	}
	seen := make(map[string]bool)
	n := 0
	for _, t := range targets {
		if !Checkable(t.URL) || seen[t.URL] {
			continue
		}
		seen[t.URL] = true
		if _, ok := cache[t.URL]; !ok {
			n++
		}
	}
	return n
}

// ==================== 状态分类与问题行联接（失效链接页用） ====================

// 条目状态分类：
// dead=确认失效(404/410) unknown=无法判断(401/403/429) suspect=疑似(超时/连接错误/5xx/其他>=400)
// intranet=内网目标失败（容器/跨网段误报高发，单列由浏览器侧复核） ok=正常或无记录
const (
	ClassDead     = "dead"
	ClassUnknown  = "unknown"
	ClassSuspect  = "suspect"
	ClassIntranet = "intranet"
	ClassOK       = "ok"
)

// Classify 按检查结果与 URL 归类。intranet 优先：内网失败不参与其他计数。
// 注意：errString("") 仍是非 nil error 接口——必须先判空串再转换，
// 否则所有条目（含 HTTP 200）都会被误判为失效。
func Classify(e data.LinkCheckEntry, rawurl string) string {
	var err error
	if e.Err != "" {
		err = errString(e.Err)
	}
	if !Dead(e.Code, err) {
		return ClassOK
	}
	if IsIntranet(rawurl) {
		return ClassIntranet
	}
	switch e.Code {
	case 404, 410:
		return ClassDead
	case 401, 403, 429:
		return ClassUnknown
	}
	return ClassSuspect
}

type errString string

func (e errString) Error() string { return string(e) }

// ProblemRow 是失效链接页的展示行：条目身份（含索引）+ 检查结果 + 分类。
type ProblemRow struct {
	Target
	Code      int
	Err       string
	CheckedAt int64
	Dismissed bool
	Class     string
}

// ProblemItems 联接缓存与当前条目，返回全部非正常行（不含 ok/未检查）。
// 已删除条目的缓存残留自然不联接（CollectTargets 只出当前数据）。
func ProblemItems() []ProblemRow {
	cache := data.LinkCheckCache()
	targets, err := CollectTargets()
	if err != nil {
		return nil
	}
	var out []ProblemRow
	for _, t := range targets {
		e, ok := cache[t.URL]
		if !ok {
			continue
		}
		class := Classify(e, t.URL)
		if class == ClassOK {
			continue
		}
		out = append(out, ProblemRow{
			Target:    t,
			Code:      e.Code,
			Err:       e.Err,
			CheckedAt: e.At,
			Dismissed: e.Dismissed,
			Class:     class,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Class != out[j].Class {
			return out[i].Class < out[j].Class
		}
		return out[i].URL < out[j].URL
	})
	return out
}
