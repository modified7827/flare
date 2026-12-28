package favicon

import (
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/define"
	"github.com/modified7827/flare/config/model"
	"github.com/modified7827/flare/internal/fn"
)

// 图标刷新/重试配置的默认值与合法范围；设置页同样按此校验。
const (
	DefaultIconRefreshDays = 7
	MaxIconRefreshDays     = 90
	DefaultIconRetryHours  = 24
	MaxIconRetryHours      = 720
)

// EffectiveIconRefresh 把天数配置折算为刷新周期；0 或越界一律按默认值。
func EffectiveIconRefresh(days int) time.Duration {
	if days < 1 || days > MaxIconRefreshDays {
		days = DefaultIconRefreshDays
	}
	return time.Duration(days) * 24 * time.Hour
}

// EffectiveIconRetry 把小时配置折算为失败重试间隔；0 或越界一律按默认值。
func EffectiveIconRetry(hours int) time.Duration {
	if hours < 1 || hours > MaxIconRetryHours {
		hours = DefaultIconRetryHours
	}
	return time.Duration(hours) * time.Hour
}

const initialDelay = 30 * time.Second // 首次扫描延迟，避开启动高峰
const sweepInterval = time.Hour       // 之后每小时扫描一次

// defaultService 是生产实例：存储在 cwd/favicons，数据源来自已保存的书签。
var defaultService = func() *service {
	dir := "favicons"
	if cwd, err := os.Getwd(); err == nil {
		dir = filepath.Join(cwd, "favicons")
	}
	s := newService(dir, time.Now, time.Sleep, fetchOrigin)
	s.policy = defaultPolicy
	s.links = defaultLinks
	return s
}()

// policyEnabled 汇总启用条件：离线模式、配置读取失败或非 FILLING 都视为关闭。
func policyEnabled(offline bool, options model.Application, err error) bool {
	return !offline && err == nil && options.IconMode == "FILLING"
}

// defaultPolicy 每次扫描前读取最新设置：功能关闭或离线模式直接跳过。
func defaultPolicy() (bool, time.Duration, time.Duration) {
	options, err := data.GetAllSettingsOptions()
	if !policyEnabled(define.AppFlags.EnableOfflineMode, options, err) {
		return false, 0, 0
	}
	return true, EffectiveIconRefresh(options.IconRefreshDays), EffectiveIconRetry(options.IconRetryHours)
}

// collectLinks 过滤出需要图标的条目地址：非私有且无显式图标。
func collectLinks(sources ...model.Bookmarks) []string {
	var out []string
	for _, source := range sources {
		for _, item := range source.Items {
			if !item.Private && item.Icon == "" {
				out = append(out, item.URL)
			}
		}
	}
	return out
}

// defaultLinks 返回需要图标的链接：非私有且无显式图标的应用与书签。
func defaultLinks() []string {
	apps, _ := data.LoadFavoriteBookmarks()
	bookmarks, _ := data.LoadNormalBookmarks()
	return collectLinks(apps, bookmarks)
}

// Start 启动后台扫描：30 秒后首次运行，之后每小时一次；进程生命周期内常驻。
func Start() {
	go func() {
		timer := time.NewTimer(initialDelay)
		<-timer.C
		ticker := time.NewTicker(sweepInterval)
		defer ticker.Stop()
		for {
			defaultService.sweep()
			<-ticker.C
		}
	}()
}

// scanPredicate 报告某 origin 的现有记录是否需要（重新）抓取；rec 为 nil 表示无记录。
type scanPredicate func(rec *record, now time.Time) bool

// scanDue 定时扫描谓词：无记录、成功记录超过刷新周期、失败记录超过重试间隔，满足其一即抓取。
func scanDue(refresh, retry time.Duration) scanPredicate {
	return func(rec *record, now time.Time) bool {
		switch {
		case rec == nil:
			return true
		case rec.Failed:
			return now.Sub(rec.LastAttempt) > retry
		default:
			return now.Sub(rec.FetchedAt) > refresh
		}
	}
}

// scanAll 「重新抓取全部图标」谓词：忽略时间门控，一律重抓。
func scanAll(rec *record, now time.Time) bool { return true }

// scanMissingOnly 「立即获取缺失图标」谓词：只抓无记录或上次失败的 origin，无视重试间隔门控。
func scanMissingOnly(rec *record, now time.Time) bool {
	return rec == nil || rec.Failed
}

// sweep 单趟扫描：按 origin 去重后逐个判断是否到期，串行抓取且间隔至少 1 秒。
// 与手动扫描共用单飞标志：任一扫描进行中时本趟直接跳过，
// 下一小时级的定时扫描自然会补上，不会丢失抓取机会。
func (s *service) sweep() {
	enabled, refresh, retry := s.policy()
	if !enabled {
		return
	}
	if !s.scanning.CompareAndSwap(false, true) {
		slog.Debug("favicon sweep skipped: scan already in progress")
		return
	}
	defer s.scanning.Store(false)
	s.scan(scanDue(refresh, retry))
}

// scan 按 origin 去重后串行抓取，间隔至少 1 秒；pred 决定哪些 origin 需要抓取。
func (s *service) scan(pred scanPredicate) {
	seen := map[string]bool{}
	first := true
	for _, raw := range s.links() {
		origin, ok := originOf(fn.NormalizeNavigationURL(raw))
		if !ok || seen[origin] {
			continue
		}
		seen[origin] = true
		if !pred(s.snapshot(origin), s.now()) {
			continue
		}
		if !first {
			s.sleep(s.interval)
		}
		first = false
		s.fetchAndStore(origin)
	}
}

// snapshot 读取该 origin 当前记录的副本；无记录返回 nil。
func (s *service) snapshot(origin string) *record {
	s.ensureLoaded()
	s.mu.Lock()
	defer s.mu.Unlock()
	rec := s.records[originKey(origin)]
	if rec == nil {
		return nil
	}
	copy := *rec
	return &copy
}

// 手动刷新冷却时长：两个按钮共享同一冷却，任一点击后 30 分钟内两个都不可再用。
// 共享理由：两种扫描的目标站点集合高度重叠，连续触发只会双倍消耗目标站点带宽，
// 用户视角「刚抓过」的直觉也与范围无关。冷却只存内存，进程重启即重置——
// 重启后多抓一轮图标无害，接受该语义。
const manualCooldown = 30 * time.Minute

// requestManual 尝试触发一轮手动扫描：all 为 true 重抓全部，false 只抓缺失。
// 冷却检查先于单飞检查：冷却中的拒绝原因稳定为冷却，不受进行中扫描影响。
// 返回 started 表示是否成功启动；wait 为冷却剩余时间（0 表示拒绝原因是另一定时
// 扫描进行中——手动扫描本身必然已记录共享冷却，不会走到单飞拒绝）。
func (s *service) requestManual(all bool) (started bool, wait time.Duration) {
	s.mu.Lock()
	now := s.now()
	if elapsed := now.Sub(s.lastManual); elapsed < manualCooldown {
		s.mu.Unlock()
		return false, manualCooldown - elapsed
	}
	if !s.scanning.CompareAndSwap(false, true) {
		s.mu.Unlock()
		return false, 0
	}
	s.lastManual = now
	s.mu.Unlock()
	pred := scanAll
	if !all {
		pred = scanMissingOnly
	}
	go func() {
		defer s.scanning.Store(false)
		s.scan(pred)
	}()
	return true, 0
}

// manualCooldowns 两个手动按钮的冷却剩余时间；0 表示可用。
// 冷却共享，两个返回值始终相等——保留双返回值是匹配模板渲染两侧按钮的既有形状。
func (s *service) manualCooldowns() (all, missing time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r := manualCooldown - s.now().Sub(s.lastManual); r > 0 {
		return r, r
	}
	return 0, 0
}

// requestManualScope 供路由层调用：离线模式直接拒绝；图标模式非 FILLING 时仍然
// 允许——管理员显式点击即明确意图，预热缓存无害，切换到 FILLING 后立即可用。
func requestManualScope(all bool) (started bool, reason string) {
	if define.AppFlags.EnableOfflineMode {
		return false, "离线模式下不抓取图标"
	}
	started, wait := defaultService.requestManual(all)
	if started {
		return true, ""
	}
	if wait > 0 {
		minutes := int((wait + time.Minute - 1) / time.Minute)
		return false, "冷却中，请 " + strconv.Itoa(minutes) + " 分钟后再试"
	}
	return false, "图标缓存正在刷新中，请稍候"
}

// RequestRefreshAll 重新抓取全部图标：标记所有符合资格的 origin 重抓一遍；
// 抓取失败保留旧版图标，失败的按自动重试间隔后续重试。
func RequestRefreshAll() (started bool, reason string) {
	return requestManualScope(true)
}

// RequestFetchMissing 立即获取缺失图标：只抓无记录或上次失败的 origin，无视重试间隔门控。
func RequestFetchMissing() (started bool, reason string) {
	return requestManualScope(false)
}

// ManualCooldowns 两个手动按钮的冷却剩余时间（共享冷却，两值恒等），供渲染时禁用按钮；0 表示可用。
func ManualCooldowns() (allRemaining, missingRemaining time.Duration) {
	return defaultService.manualCooldowns()
}

// fetchAndStore 抓取并落盘；刷新失败时保留旧图标，只更新 lastAttempt。
func (s *service) fetchAndStore(origin string) {
	key := originKey(origin)
	now := s.now()
	body, contentType, ext, err := s.fetch(origin)
	if err != nil {
		slog.Debug("favicon fetch failed", "origin", origin, "error", err)
		s.mu.Lock()
		rec := s.records[key]
		if rec == nil {
			rec = &record{Origin: origin, Failed: true}
			s.records[key] = rec
		}
		rec.LastAttempt = now
		_ = s.saveLocked()
		s.mu.Unlock()
		return
	}
	if err := writeIconFile(s.dir, key+ext, body); err != nil {
		slog.Warn("favicon write failed", "origin", origin, "error", err)
		s.mu.Lock()
		rec := s.records[key]
		if rec == nil {
			rec = &record{Origin: origin, Failed: true}
			s.records[key] = rec
		}
		rec.LastAttempt = now
		_ = s.saveLocked()
		s.mu.Unlock()
		return
	}
	s.mu.Lock()
	old := s.records[key]
	if old != nil && old.File != "" && old.File != key+ext {
		removeIconFile(s.dir, old.File)
	}
	s.records[key] = &record{Origin: origin, File: key + ext, ContentType: contentType, FetchedAt: now, LastAttempt: now}
	if err := s.saveLocked(); err != nil {
		slog.Warn("favicon index write failed", "origin", origin, "error", err)
	}
	s.mu.Unlock()
	s.gen.Add(1)
}
