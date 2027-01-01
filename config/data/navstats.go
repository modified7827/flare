package data

import (
	"os"
	"path/filepath"
	"sync"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/modified7827/flare/config/model"
	"github.com/modified7827/flare/internal/yamlutil"
)

// 访问统计：按 URL 记录点击次数与添加时间，供主页「最常访问 / 最近添加」
// 自动排序使用。存储为数据目录下独立 navstats.yml，与书签集合解耦——
// 统计损坏不影响主页数据，丢失只意味着排序退回文件顺序。
const navStatsMaxEntries = 5000

var navStatsMu sync.Mutex

// 统计区间桶保留天数：无论外观设置选哪个统计区间（7/30/90/全部），
// 日桶一律保留 90 天，切换区间无损。
const navStatsDailyRetentionDays = 90

// NavStat 单个条目的访问统计。Daily 按 UTC  unix 日（unix/86400）记录
// 每日点击数，供固定窗口频次统计；Count/Last 保留原语义（全周期总数、
// 最后点击时间），「全部」区间与衰减分项继续使用。
type NavStat struct {
	Count int           `yaml:"count"`
	Last  int64         `yaml:"last,omitempty"`
	Added int64         `yaml:"added,omitempty"`
	Daily map[int64]int `yaml:"daily,omitempty"`
}

// unixDay 返回时刻所属的 UTC unix 日序号。
func unixDay(ts int64) int64 {
	return ts / 86400
}

// copyDaily 深拷贝日桶表，nil 保持 nil。
func copyDaily(src map[int64]int) map[int64]int {
	if src == nil {
		return nil
	}
	out := make(map[int64]int, len(src))
	for d, n := range src {
		out[d] = n
	}
	return out
}

// pruneDaily 丢弃超出保留窗口的日桶（保留今天与前 89 天）。
func pruneDaily(daily map[int64]int, today int64) {
	for d := range daily {
		if d < today-(navStatsDailyRetentionDays-1) {
			delete(daily, d)
		}
	}
}

type navStatsFile struct {
	Bookmarks map[string]NavStat `yaml:"bookmarks,omitempty"`
	Apps      map[string]NavStat `yaml:"apps,omitempty"`
}

func navStatsPath() string {
	root, err := os.Getwd()
	if err != nil {
		return "navstats.yml"
	}
	return filepath.Join(root, "navstats.yml")
}

func validStatsCollection(name string) bool {
	return name == "bookmarks" || name == "apps"
}

func statsMap(f *navStatsFile, collection string) map[string]NavStat {
	if collection == "apps" {
		if f.Apps == nil {
			f.Apps = make(map[string]NavStat)
		}
		return f.Apps
	}
	if f.Bookmarks == nil {
		f.Bookmarks = make(map[string]NavStat)
	}
	return f.Bookmarks
}

// loadNavStats 读取统计；文件缺失/损坏返回空表（统计是辅助数据，
// 损坏不应阻断正常操作）。
func loadNavStats() *navStatsFile {
	f := &navStatsFile{}
	raw, err := os.ReadFile(filepath.Clean(navStatsPath()))
	if err != nil {
		return f
	}
	if err := yamlutil.UnmarshalStrict(raw, f); err != nil {
		return &navStatsFile{}
	}
	return f
}

func saveNavStats(f *navStatsFile) bool {
	raw, err := yaml.Marshal(f)
	if err != nil {
		return false
	}
	return atomicBookmarkWrite(navStatsPath(), raw, 0600) == nil
}

// navStatsMove 编辑导致 URL 变更时迁移统计条目：计数/日桶/添加时间
// 全部保留随新 URL 迁移，迁移后不表现为「新添加」。旧 URL 无统计则无事发生。
func navStatsMove(collection, oldURL, newURL string) {
	if !validStatsCollection(collection) || oldURL == "" || newURL == "" || oldURL == newURL {
		return
	}
	navStatsMu.Lock()
	defer navStatsMu.Unlock()
	f := loadNavStats()
	m := statsMap(f, collection)
	stat, ok := m[oldURL]
	if !ok {
		return
	}
	m[newURL] = stat
	delete(m, oldURL)
	saveNavStats(f)
}

// NavStatsFor 返回集合统计的独立副本，调用方可安全读改。
func NavStatsFor(collection string) map[string]NavStat {
	if !validStatsCollection(collection) {
		return nil
	}
	navStatsMu.Lock()
	defer navStatsMu.Unlock()
	f := loadNavStats()
	src := statsMap(f, collection)
	out := make(map[string]NavStat, len(src))
	for u, s := range src {
		s.Daily = copyDaily(s.Daily)
		out[u] = s
	}
	return out
}

// RecordNavHit 记录一次条目点击。仅统计仍存在于集合中的 URL，
// 防止任意参数注入撑大统计文件。
func RecordNavHit(collection, url string) {
	if !validStatsCollection(collection) || url == "" {
		return
	}
	doc, _, err := BookmarkSnapshot(collection)
	if err != nil {
		return
	}
	exists := false
	for _, b := range doc.Items {
		if b.URL == url {
			exists = true
			break
		}
	}
	if !exists {
		return
	}
	navStatsMu.Lock()
	defer navStatsMu.Unlock()
	f := loadNavStats()
	m := statsMap(f, collection)
	if _, ok := m[url]; !ok && len(m) >= navStatsMaxEntries {
		return
	}
	s := m[url]
	now := time.Now().Unix()
	today := unixDay(now)
	// 旧数据迁移：无日桶但有点击总数的条目，把总数视为「最后点击当天」
	// 的一个桶——只有 Last 落在统计窗口内时它才参与窗口计数。
	if len(s.Daily) == 0 && s.Count > 0 && s.Last > 0 {
		s.Daily = map[int64]int{unixDay(s.Last): s.Count}
	}
	if s.Daily == nil {
		s.Daily = make(map[int64]int)
	}
	s.Daily[today]++
	pruneDaily(s.Daily, today)
	s.Count++
	s.Last = now
	m[url] = s
	saveNavStats(f)
}

// navStatsCaptureAdded 提交成功后调用（bookmarkMu 持锁中，与回收站捕获同一
// 锁序）：把本次新增的条目登记添加时间。已存在的 URL 刷新添加时间——
// 删除后重新添加按「最近添加」对待。
func navStatsCaptureAdded(collection string, added []model.Bookmark) {
	if !validStatsCollection(collection) || len(added) == 0 {
		return
	}
	navStatsMu.Lock()
	defer navStatsMu.Unlock()
	f := loadNavStats()
	m := statsMap(f, collection)
	now := time.Now().Unix()
	for _, b := range added {
		s := m[b.URL]
		s.Added = now
		m[b.URL] = s
	}
	for url := range m {
		if len(m) <= navStatsMaxEntries {
			break
		}
		delete(m, url)
	}
	saveNavStats(f)
}
