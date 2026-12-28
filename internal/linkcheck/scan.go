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

// Target 是一个待检查条目。
type Target struct {
	Collection string
	Name       string
	URL        string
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
	scanMu sync.Mutex
	state  State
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
	for _, b := range apps.Copy().Items {
		out = append(out, Target{Collection: "apps", Name: b.Name, URL: b.URL})
	}
	for _, b := range bookmarks.Copy().Items {
		out = append(out, Target{Collection: "bookmarks", Name: b.Name, URL: b.URL})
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
	scanMu.Unlock()

	go run(targets, force)
	return true
}

func run(targets []Target, force bool) {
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
	for _, w := range queue {
		jobs <- w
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
