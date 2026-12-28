package data

import (
	"log"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/modified7827/flare/config/model"
	"github.com/modified7827/flare/internal/yamlutil"
)

// 回收站：条目删除的安全网。捕获发生在 CommitBookmarkImportChecked 提交后，
// 对所有删除来源（API、批量、编辑器、导入替换）统一生效。
//
// 生命周期：保留 30 天，容量上限 500 条，超限按删除时间先进先出淘汰。
// 存储为数据目录下独立 recyclebin.yml，与书签集合解耦——回收站损坏不影响主页数据。
const (
	recycleKeepDays  = 30
	recycleMaxEntries = 500
)

var recycleMu sync.Mutex

func recycleBinPath() string {
	root, err := os.Getwd()
	if err != nil {
		return "recyclebin.yml"
	}
	return filepath.Join(root, "recyclebin.yml")
}

type recycleBinFile struct {
	Entries []model.RecycleEntry `yaml:"entries"`
}

// loadRecycleBin 读取回收站；文件缺失/损坏返回空清单（回收站是尽力而为的安全网，
// 损坏不应阻断正常操作）。
func loadRecycleBin() []model.RecycleEntry {
	raw, err := os.ReadFile(filepath.Clean(recycleBinPath()))
	if err != nil {
		return nil
	}
	var bin recycleBinFile
	if err := yamlutil.UnmarshalStrict(raw, &bin); err != nil {
		return nil
	}
	return bin.Entries
}

func saveRecycleBin(entries []model.RecycleEntry) bool {
	raw, err := yaml.Marshal(recycleBinFile{Entries: entries})
	if err != nil {
		return false
	}
	return atomicBookmarkWrite(recycleBinPath(), raw, 0600) == nil
}

// pruneRecycleBin 淘汰过期与超量条目，返回是否产生变化。
func pruneRecycleBin(entries []model.RecycleEntry) ([]model.RecycleEntry, bool) {
	cutoff := time.Now().AddDate(0, 0, -recycleKeepDays).Unix()
	kept := entries[:0]
	changed := false
	for _, e := range entries {
		if e.DeletedAt >= cutoff {
			kept = append(kept, e)
		} else {
			changed = true
		}
	}
	if len(kept) > recycleMaxEntries {
		sort.SliceStable(kept, func(i, j int) bool { return kept[i].DeletedAt < kept[j].DeletedAt })
		kept = kept[len(kept)-recycleMaxEntries:]
		changed = true
	}
	return kept, changed
}

// recycleCaptureRemoved 提交成功后调用：把实际删除的条目整体入站
//（best-effort，失败只记日志）。调用方持有 bookmarkMu，单向锁序安全。
func recycleCaptureRemoved(collection string, removed []model.Bookmark) {
	recycleMu.Lock()
	defer recycleMu.Unlock()
	entries := loadRecycleBin()
	now := time.Now().Unix()
	added := false
	for _, b := range removed {
		entries = append(entries, model.RecycleEntry{
			ID:         GenerateRandomString(16),
			Name:       b.Name,
			URL:        b.URL,
			Icon:       b.Icon,
			Desc:       b.Desc,
			Private:    b.Private,
			Category:   b.Category,
			Collection: collection,
			DeletedAt:  now,
		})
		added = true
	}
	if !added {
		return
	}
	if kept, changed := pruneRecycleBin(entries); changed {
		entries = kept
	}
	if !saveRecycleBin(entries) {
		log.Println("recyclebin: 写入失败")
	}
}

// RecycleList 返回当前回收站条目（先淘汰过期项），按删除时间倒序。
func RecycleList() []model.RecycleEntry {
	recycleMu.Lock()
	defer recycleMu.Unlock()
	entries := loadRecycleBin()
	if kept, changed := pruneRecycleBin(entries); changed {
		entries = kept
		if !saveRecycleBin(entries) {
			log.Println("recyclebin: 淘汰写回失败")
		}
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].DeletedAt > entries[j].DeletedAt })
	return entries
}

// RecyclePurge 彻底删除指定条目；ids 为空表示清空全部。返回实际删除数量。
func RecyclePurge(ids []string) (int, error) {
	recycleMu.Lock()
	defer recycleMu.Unlock()
	entries := loadRecycleBin()
	if len(ids) == 0 {
		n := len(entries)
		if n > 0 && !saveRecycleBin(nil) {
			return 0, os.ErrPermission
		}
		return n, nil
	}
	want := make(map[string]bool, len(ids))
	for _, id := range ids {
		want[id] = true
	}
	kept := entries[:0]
	removed := 0
	for _, e := range entries {
		if want[e.ID] {
			removed++
		} else {
			kept = append(kept, e)
		}
	}
	if removed > 0 && !saveRecycleBin(kept) {
		return 0, os.ErrPermission
	}
	return removed, nil
}

// RecycleRestore 把指定条目恢复到原集合；URL 已存在的跳过并移除回收站记录，
// 所属分类已消失的按无分类恢复。返回恢复/跳过数量。
//
// 锁序约束：recycleMu 只保护回收站文件本身，快照/提交期间必须释放——
// 提交路径内部会在 bookmarkMu 持有期间捕获删除（反向取锁），
// 持 recycleMu 调 CommitBookmarkImportChecked 会构成锁环。
func RecycleRestore(ids []string) (restored, skipped int, err error) {
	recycleMu.Lock()
	entries := loadRecycleBin()
	recycleMu.Unlock()

	want := make(map[string]bool, len(ids))
	for _, id := range ids {
		want[id] = true
	}
	byCollection := map[string][]model.RecycleEntry{}
	for _, e := range entries {
		if want[e.ID] {
			byCollection[e.Collection] = append(byCollection[e.Collection], e)
		}
	}
	restoredIDs := map[string]bool{}
	for collection, group := range byCollection {
		doc, version, snapErr := BookmarkSnapshot(collection)
		if snapErr != nil {
			return restored, skipped, snapErr
		}
		existing := make(map[string]bool, len(doc.Items))
		for _, b := range doc.Items {
			existing[b.URL] = true
		}
		validCats := make(map[string]bool, len(doc.Categories))
		for _, cat := range doc.Categories {
			validCats[cat.ID] = true
		}
		for _, e := range group {
			if existing[e.URL] {
				skipped++
				restoredIDs[e.ID] = true // 已存在等价条目，视为恢复完成
				continue
			}
			b := model.Bookmark{
				Name: e.Name, URL: e.URL, Icon: e.Icon,
				Desc: e.Desc, Private: e.Private,
			}
			if validCats[e.Category] {
				b.Category = e.Category
			}
			doc.Items = append(doc.Items, b)
			restored++
			restoredIDs[e.ID] = true
		}
		if commitErr := CommitBookmarkImportChecked(collection, version, doc, nil); commitErr != nil {
			return restored, skipped, commitErr
		}
	}
	recycleMu.Lock()
	defer recycleMu.Unlock()
	// 重读而非复用快照：提交期间可能有并发入站/清除，只删确认的 ID。
	current := loadRecycleBin()
	kept := current[:0]
	for _, e := range current {
		if !restoredIDs[e.ID] {
			kept = append(kept, e)
		}
	}
	if len(kept) != len(current) && !saveRecycleBin(kept) {
		return restored, skipped, os.ErrPermission
	}
	return restored, skipped, nil
}
