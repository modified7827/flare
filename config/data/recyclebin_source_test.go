package data

import (
	"strconv"
	"testing"
	"time"

	"github.com/modified7827/flare/config/model"
	"github.com/stretchr/testify/require"
)

// 删除来源经提交隘口落站：api/import/deadlink 透传，空值读作 manual。
func TestRecycleSourceCapture(t *testing.T) {
	t.Chdir(t.TempDir())
	require.True(t, SaveNormalBookmarks(model.Bookmarks{
		Categories: []model.Category{{ID: "cat1", Name: "分组一"}},
		Items: []model.Bookmark{
			{Name: "a", URL: "https://a.example", Category: "cat1"},
			{Name: "b", URL: "https://b.example"},
			{Name: "c", URL: "https://c.example"},
		},
	}))

	// API 来源：通过 CommitBookmarkImportSource 删除 a
	doc, version, err := BookmarkSnapshot("bookmarks")
	require.NoError(t, err)
	doc.Items = doc.Items[1:]
	require.NoError(t, CommitBookmarkImportSource("bookmarks", version, doc, nil, "api"))

	// 导入来源：删除 b
	doc, version, err = BookmarkSnapshot("bookmarks")
	require.NoError(t, err)
	doc.Items = doc.Items[1:]
	require.NoError(t, CommitBookmarkImportSource("bookmarks", version, doc, nil, "import"))

	// 默认（manual）：删除 c
	doc, version, err = BookmarkSnapshot("bookmarks")
	require.NoError(t, err)
	doc.Items = doc.Items[1:]
	require.NoError(t, CommitBookmarkImportChecked("bookmarks", version, doc, nil))

	entries := RecycleList()
	require.Len(t, entries, 3)
	byURL := map[string]model.RecycleEntry{}
	for _, e := range entries {
		byURL[e.URL] = e
	}
	require.Equal(t, "api", byURL["https://a.example"].Source)
	require.Equal(t, "import", byURL["https://b.example"].Source)
	require.Equal(t, "", byURL["https://c.example"].Source, "空值读作 manual（页面层归一）")
	// 删除时的分组名快照
	require.Equal(t, "分组一", byURL["https://a.example"].CategoryName)
	require.Equal(t, "cat1", byURL["https://a.example"].Category)
}

// 恢复时原分组 ID 消失：有同名分组复用，否则按快照名重建（沿用原 ID）。
func TestRecycleRestoreRecreatesCategory(t *testing.T) {
	t.Chdir(t.TempDir())
	require.True(t, SaveNormalBookmarks(model.Bookmarks{
		Categories: []model.Category{{ID: "cat1", Name: "运维"}},
		Items:      []model.Bookmark{{Name: "x", URL: "https://x.example", Category: "cat1"}},
	}))
	doc, version, err := BookmarkSnapshot("bookmarks")
	require.NoError(t, err)
	// 分组与条目一起删（分组先消失的场景）
	doc.Items = nil
	doc.Categories = nil
	require.NoError(t, CommitBookmarkImportChecked("bookmarks", version, doc, nil))

	entries := RecycleList()
	require.Len(t, entries, 1)
	restored, _, err := RecycleRestore([]string{entries[0].ID}, true)
	require.NoError(t, err)
	require.Equal(t, 1, restored)

	doc, _, err = BookmarkSnapshot("bookmarks")
	require.NoError(t, err)
	require.Len(t, doc.Categories, 1, "分组被重建")
	require.Equal(t, "运维", doc.Categories[0].Name)
	require.Equal(t, "cat1", doc.Categories[0].ID, "原 ID 空闲时沿用")
	require.False(t, doc.Categories[0].Private)
	require.Len(t, doc.Items, 1)
	require.Equal(t, "cat1", doc.Items[0].Category)
}

// 原分组 ID 消失但存在同名分组（不同 ID）：复用同名分组而不重建。
func TestRecycleRestoreReusesSameNameCategory(t *testing.T) {
	t.Chdir(t.TempDir())
	require.True(t, SaveNormalBookmarks(model.Bookmarks{
		Categories: []model.Category{{ID: "cat1", Name: "运维"}},
		Items:      []model.Bookmark{{Name: "x", URL: "https://x.example", Category: "cat1"}},
	}))
	doc, version, err := BookmarkSnapshot("bookmarks")
	require.NoError(t, err)
	doc.Items = nil
	require.NoError(t, CommitBookmarkImportChecked("bookmarks", version, doc, nil))

	// 用同名不同 ID 的分组替换
	doc, version, err = BookmarkSnapshot("bookmarks")
	require.NoError(t, err)
	doc.Categories = []model.Category{{ID: "cat-new", Name: "运维"}}
	require.NoError(t, CommitBookmarkImportChecked("bookmarks", version, doc, nil))

	entries := RecycleList()
	require.Len(t, entries, 1)
	restored, _, err := RecycleRestore([]string{entries[0].ID}, true)
	require.NoError(t, err)
	require.Equal(t, 1, restored)

	doc, _, err = BookmarkSnapshot("bookmarks")
	require.NoError(t, err)
	require.Len(t, doc.Categories, 1, "不重复重建")
	require.Equal(t, "cat-new", doc.Items[0].Category, "复用同名分组")
}

// 无自动过期：30 天前的条目不会被淘汰；容量超 500 按 FIFO 淘汰。
func TestRecycleNoExpiryButCapped(t *testing.T) {
	t.Chdir(t.TempDir())
	old := time.Now().AddDate(0, 0, -90).Unix()
	entries := make([]model.RecycleEntry, 0, 502)
	for i := 0; i < 502; i++ {
		entries = append(entries, model.RecycleEntry{
			ID: "e" + strconv.Itoa(i), Name: "n", URL: "https://x" + strconv.Itoa(i) + ".example",
			Collection: "bookmarks", DeletedAt: old + int64(i),
		})
	}
	require.True(t, saveRecycleBin(entries))

	// prune 不因时间淘汰：502 条只按容量裁到 500，最老的 2 条出队
	kept, changed := pruneRecycleBin(entries)
	require.True(t, changed)
	require.Len(t, kept, 500)
	for _, e := range kept {
		require.NotEqual(t, "e0", e.ID)
		require.NotEqual(t, "e1", e.ID)
	}
	// 全部 500 条内哪怕 90 天前也保留（无过期）
	require.Equal(t, "e2", kept[0].ID)
}

// RecyclePurgeOlderThan：只删早于 N 天的条目。
func TestRecyclePurgeOlderThan(t *testing.T) {
	t.Chdir(t.TempDir())
	now := time.Now()
	entries := []model.RecycleEntry{
		{ID: "old1", URL: "https://o1.example", Collection: "bookmarks", DeletedAt: now.AddDate(0, 0, -40).Unix()},
		{ID: "old2", URL: "https://o2.example", Collection: "bookmarks", DeletedAt: now.AddDate(0, 0, -31).Unix()},
		{ID: "new1", URL: "https://n1.example", Collection: "bookmarks", DeletedAt: now.AddDate(0, 0, -5).Unix()},
	}
	require.True(t, saveRecycleBin(entries))
	removed, err := RecyclePurgeOlderThan(30)
	require.NoError(t, err)
	require.Equal(t, 2, removed)
	left := RecycleList()
	require.Len(t, left, 1)
	require.Equal(t, "new1", left[0].ID)
}

