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

// NavStat 单个条目的访问统计。
type NavStat struct {
	Count int   `yaml:"count"`
	Last  int64 `yaml:"last,omitempty"`
	Added int64 `yaml:"added,omitempty"`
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
	s.Count++
	s.Last = time.Now().Unix()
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
