package data

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/modified7827/flare/config/model"
	"github.com/modified7827/flare/internal/yamlutil"
)

// All in-process bookmark writers share this lock, including the legacy editor.
var bookmarkMu sync.RWMutex

// ErrBookmarkConflict indicates that a preview no longer matches the on-disk file.
var ErrBookmarkReadOnly = errors.New("configuration is read-only")

var ErrBookmarkConflict = errors.New("书签已发生变化，请重新预览")

const bookmarkBackupDir = ".flare-bookmark-backups"

// bookmarkCollectionPaths maps input to literal filenames before any filesystem access.
func bookmarkCollectionPaths(name string) (path, prefix string, err error) {
	switch name {
	case "bookmarks":
		return getConfigPath("bookmarks"), "bookmarks-", nil
	case "apps":
		return getConfigPath("apps"), "apps-", nil
	default:
		return "", "", fmt.Errorf("无效的数据类型")
	}
}
func bookmarkVersion(raw []byte) string { sum := sha256.Sum256(raw); return hex.EncodeToString(sum[:]) }

// BookmarkSnapshot reads disk rather than the display cache to detect external edits.
func BookmarkSnapshot(name string) (model.Bookmarks, string, error) {
	bookmarkMu.Lock()
	defer bookmarkMu.Unlock()
	path, _, err := bookmarkCollectionPaths(name)
	if err != nil {
		return model.Bookmarks{}, "", err
	}
	if !checkExists(path) {
		if _, initErr := initBookmarks(path, name == "apps"); initErr != nil {
			return model.Bookmarks{}, "", initErr
		}
	}
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return model.Bookmarks{}, "", err
	}
	var src model.Bookmarks
	if err = yamlutil.DecodeBookmarks(raw, &src, name == "apps"); err != nil {
		return src, "", err
	}
	return src, bookmarkVersion(raw), nil
}

// atomicBookmarkWrite stages in the destination directory, syncs and renames on the same filesystem.
func atomicBookmarkWrite(path string, raw []byte, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".flare-transfer-*")
	if err != nil {
		return err
	}
	temp := f.Name()
	defer func() { _ = os.Remove(temp) }()
	if err = f.Chmod(mode); err == nil {
		_, err = f.Write(raw)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(temp, path)
}

// CommitBookmarkImport backs up and atomically replaces one collection if unchanged.
func CommitBookmarkImport(name, version string, next model.Bookmarks) error {
	return CommitBookmarkImportChecked(name, version, next, nil)
}

func CommitBookmarkImportChecked(name, version string, next model.Bookmarks, check func() error) error {
	return commitBookmarkImportRename(name, version, next, check, nil, "")
}

// CommitBookmarkImportSource 与 CommitBookmarkImportChecked 相同，额外标记
// 本次提交中删除条目的回收站来源（deadlink/api/import；空值=manual）。
func CommitBookmarkImportSource(name, version string, next model.Bookmarks, check func() error, source string) error {
	return commitBookmarkImportRename(name, version, next, check, nil, source)
}

// BookmarkRename 标记编辑提交中的 URL 变更（old→new）。该对不进入
// 回收站/新增统计的 diff 捕获——重命名是编辑而非删除+新增；
// 统计条目随 URL 迁移，计数/日桶/添加时间全部保留。
type BookmarkRename struct{ OldURL, NewURL string }

func commitBookmarkImportRename(name, version string, next model.Bookmarks, check func() error, rename *BookmarkRename, source string) error {
	bookmarkMu.Lock()
	defer bookmarkMu.Unlock()
	path, prefix, err := bookmarkCollectionPaths(name)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return err
	}
	if bookmarkVersion(raw) != version {
		return ErrBookmarkConflict
	}
	out, err := yamlutil.MergeBookmarks(raw, next)
	if err != nil {
		return err
	}
	var target model.Bookmarks
	if err = yamlutil.DecodeBookmarks(out, &target, name == "apps"); err != nil {
		return err
	}
	// 回收站 diff：合并后缺失的条目视为删除，提交成功后入站。
	var prior model.Bookmarks
	if err = yamlutil.DecodeBookmarks(raw, &prior, name == "apps"); err != nil {
		return err
	}
	removed := removedBookmarks(prior.Items, target.Items)
	added := removedBookmarks(target.Items, prior.Items)
	if rename != nil {
		// 编辑重命名对不属于删除/新增：回收站捕获只服务真实删除。
		removed = removeBookmarkURL(removed, rename.OldURL)
		added = removeBookmarkURL(added, rename.NewURL)
	}
	if err = os.MkdirAll(bookmarkBackupDir, 0700); err != nil {
		return fmt.Errorf("创建备份目录: %w", err)
	}
	// Reject symlinked backup directories; downloads only use server-generated names.
	info, err := os.Lstat(bookmarkBackupDir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("备份目录无效")
	}
	backup := filepath.Join(bookmarkBackupDir, prefix+time.Now().UTC().Format("20060102T150405.000000000")+"-"+GenerateRandomString(12)+".yml")
	if err = atomicBookmarkWrite(backup, raw, 0600); err != nil {
		return fmt.Errorf("保存导入前备份: %w", err)
	}
	info, err = os.Stat(path)
	if err != nil {
		return err
	}
	if info.Mode().Perm()&0222 == 0 {
		return fmt.Errorf("%w: %s", ErrBookmarkReadOnly, name)
	}
	if check != nil {
		if err = check(); err != nil {
			return err
		}
	}
	if err = atomicBookmarkWrite(path, out, info.Mode().Perm()); err != nil {
		return err
	}
	invalidateFileCache(name)
	if len(removed) > 0 {
		catNames := make(map[string]string, len(prior.Categories))
		for _, cat := range prior.Categories {
			catNames[cat.ID] = cat.Name
		}
		recycleCaptureRemoved(name, removed, source, catNames)
	}
	if len(added) > 0 {
		navStatsCaptureAdded(name, added)
	}
	if rename != nil {
		navStatsMove(name, rename.OldURL, rename.NewURL)
	}
	return nil
}

// removeBookmarkURL 返回剔除指定 URL 后的条目切片。
func removeBookmarkURL(items []model.Bookmark, url string) []model.Bookmark {
	out := items[:0]
	for _, b := range items {
		if b.URL != url {
			out = append(out, b)
		}
	}
	return out
}

// CommitBookmarkEdit 与 CommitBookmarkMutation 同为乐观锁重试提交，
// 但 mutate 可声明一次 URL 重命名（编辑条目时地址变更）：
// 重命名对不进回收站、不以新添加出现，统计条目随新 URL 迁移。
func CommitBookmarkEdit(collection string, mutate func(doc *model.Bookmarks) (*BookmarkRename, error)) error {
	for attempt := 0; attempt < 3; attempt++ {
		doc, version, err := BookmarkSnapshot(collection)
		if err != nil {
			return err
		}
		rename, err := mutate(&doc)
		if err != nil {
			return err
		}
		err = commitBookmarkImportRename(collection, version, doc, nil, rename, "")
		if errors.Is(err, ErrBookmarkConflict) {
			continue
		}
		return err
	}
	return ErrBookmarkConflict
}

// CommitBookmarkMutation 是「快照→变更→版本校验提交」的通用重试封装，
// 冲突时重放最多 3 次。页面/服务端点共用，避免各处手写乐观锁循环。
func CommitBookmarkMutation(collection string, mutate func(doc *model.Bookmarks) error) error {
	return CommitBookmarkMutationSource(collection, mutate, "")
}

// CommitBookmarkMutationSource 与 CommitBookmarkMutation 相同，
// 额外标记删除条目的回收站来源（如死链清理传 deadlink）。
func CommitBookmarkMutationSource(collection string, mutate func(doc *model.Bookmarks) error, mutationSource string) error {
	for attempt := 0; attempt < 3; attempt++ {
		doc, version, err := BookmarkSnapshot(collection)
		if err != nil {
			return err
		}
		if err = mutate(&doc); err != nil {
			return err
		}
		err = commitBookmarkImportRename(collection, version, doc, nil, nil, mutationSource)
		if errors.Is(err, ErrBookmarkConflict) {
			continue
		}
		return err
	}
	return ErrBookmarkConflict
}

// removedBookmarks 返回 before 中存在、after 中缺失的条目——即本次提交
// 实际删除的集合。多集正确：同一 URL 出现多次时按完整身份（名称/图标/
// 描述/分组）优先配对，剩余同 URL 出现按位置配对，未配对的 before 出现
// 才算删除——两条同 URL 条目删一条时捕获的必是被删那条而非随机一方。
func removedBookmarks(before, after []model.Bookmark) []model.Bookmark {
	beforeUsed := make([]bool, len(before))
	afterUsed := make([]bool, len(after))
	// 第一遍：完整身份精确配对（同 URL 的孪生条目靠名称/分组区分）。
	type identity struct{ url, name, icon, desc, category string }
	beforeByID := make(map[identity][]int, len(before))
	for i, b := range before {
		id := identity{b.URL, b.Name, b.Icon, b.Desc, b.Category}
		beforeByID[id] = append(beforeByID[id], i)
	}
	for j, a := range after {
		id := identity{a.URL, a.Name, a.Icon, a.Desc, a.Category}
		if idxs := beforeByID[id]; len(idxs) > 0 {
			beforeUsed[idxs[0]] = true
			afterUsed[j] = true
			beforeByID[id] = idxs[1:]
		}
	}
	// 第二遍：剩余同 URL 出现按位置顺序配对（无法区分身份时的兜底）。
	beforeByURL := make(map[string][]int)
	for i, b := range before {
		if !beforeUsed[i] {
			beforeByURL[b.URL] = append(beforeByURL[b.URL], i)
		}
	}
	for j, a := range after {
		if afterUsed[j] {
			continue
		}
		if idxs := beforeByURL[a.URL]; len(idxs) > 0 {
			beforeUsed[idxs[0]] = true
			afterUsed[j] = true
			beforeByURL[a.URL] = idxs[1:]
		}
	}
	var removed []model.Bookmark
	for i, b := range before {
		if !beforeUsed[i] {
			removed = append(removed, b)
		}
	}
	return removed
}

// LatestBookmarkBackup returns the newest server-generated backup for a collection.
func LatestBookmarkBackup(name string) ([]byte, time.Time, error) {
	bookmarkMu.RLock()
	defer bookmarkMu.RUnlock()
	_, prefix, err := bookmarkCollectionPaths(name)
	if err != nil {
		return nil, time.Time{}, err
	}
	entries, err := os.ReadDir(bookmarkBackupDir)
	if err != nil {
		return nil, time.Time{}, err
	}
	var names []string
	for _, entry := range entries {
		if entry.Type().IsRegular() && strings.HasPrefix(entry.Name(), prefix) && strings.HasSuffix(entry.Name(), ".yml") {
			names = append(names, entry.Name())
		}
	}
	if len(names) == 0 {
		return nil, time.Time{}, os.ErrNotExist
	}
	sort.Strings(names)
	path := filepath.Join(bookmarkBackupDir, names[len(names)-1])
	info, err := os.Stat(path)
	if err != nil {
		return nil, time.Time{}, err
	}
	raw, err := os.ReadFile(filepath.Clean(path))
	return raw, info.ModTime(), err
}

// RawBookmarkSnapshot returns validated source bytes for lossless YAML export.
func RawBookmarkSnapshot(name string) ([]byte, error) {
	bookmarkMu.RLock()
	defer bookmarkMu.RUnlock()
	path, _, err := bookmarkCollectionPaths(name)
	if err != nil {
		return nil, err
	}
	// #nosec G304 -- bookmarkCollectionPaths accepts only the fixed apps/bookmarks collections.
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var value model.Bookmarks
	if err = yamlutil.DecodeBookmarks(raw, &value, name == "apps"); err != nil {
		return nil, err
	}
	return raw, nil
}
