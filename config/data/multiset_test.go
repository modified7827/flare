package data

import (
	"testing"

	"github.com/modified7827/flare/config/model"
	"github.com/stretchr/testify/require"
)

// removedBookmarks 的多集正确性：两条同 URL 条目删除其中一条时，
// 必须恰好捕获被删的那条（保留方按索引位置对应），漏捕获=回收站丢数据。
func TestRemovedBookmarksMultiset(t *testing.T) {
	before := []model.Bookmark{
		{Name: "first", URL: "https://dup.example", Category: "cat-a"},
		{Name: "second", URL: "https://dup.example", Category: "cat-b"},
		{Name: "other", URL: "https://other.example"},
	}
	// 删除第二条（保留第一条）
	after := []model.Bookmark{
		{Name: "first", URL: "https://dup.example", Category: "cat-a"},
		{Name: "other", URL: "https://other.example"},
	}
	removed := removedBookmarks(before, after)
	require.Len(t, removed, 1, "恰好捕获一条")
	require.Equal(t, "second", removed[0].Name, "捕获的是被删的那条而非保留方")
	require.Equal(t, "cat-b", removed[0].Category)

	// 删除第一条（保留第二条）：位置对齐应捕获 first
	after2 := []model.Bookmark{
		{Name: "second", URL: "https://dup.example", Category: "cat-b"},
		{Name: "other", URL: "https://other.example"},
	}
	removed2 := removedBookmarks(before, after2)
	require.Len(t, removed2, 1)
	require.Equal(t, "first", removed2[0].Name)

	// 两条全删：捕获两条
	removed3 := removedBookmarks(before, []model.Bookmark{{Name: "other", URL: "https://other.example"}})
	require.Len(t, removed3, 2)
}
