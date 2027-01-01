package data

import (
	"testing"

	"github.com/modified7827/flare/config/model"
	"github.com/stretchr/testify/require"
)

// 免登录模式（allowPrivate=false）：私有条目跳过恢复并留在回收站；
// 公开条目正常恢复。登录模式（true）全部恢复。
func TestRecycleRestoreSkipsPrivateWhenDisallowed(t *testing.T) {
	t.Chdir(t.TempDir())
	require.True(t, SaveNormalBookmarks(model.Bookmarks{Items: []model.Bookmark{{Name: "keep", URL: "https://keep.example"}}}))

	// 造回收站：一私有一公开
	recycleCaptureRemoved("bookmarks", []model.Bookmark{
		{Name: "sec", URL: "https://sec.example", Private: true},
		{Name: "pub", URL: "https://pub.example"},
	}, "", nil)
	entries := RecycleList()
	require.Len(t, entries, 2)
	ids := []string{entries[0].ID, entries[1].ID}

	restored, skipped, err := RecycleRestore(ids, false)
	require.NoError(t, err)
	require.Equal(t, 1, restored, "公开条目恢复")
	require.Equal(t, 1, skipped, "私有条目跳过")

	// 私有条目仍在回收站，公开条目已出站
	left := RecycleList()
	require.Len(t, left, 1)
	require.True(t, left[0].Private)
	require.Equal(t, "https://sec.example", left[0].URL)

	// 登录模式：私有条目可恢复出站
	restored, _, err = RecycleRestore([]string{left[0].ID}, true)
	require.NoError(t, err)
	require.Equal(t, 1, restored)
	require.Empty(t, RecycleList())
}
