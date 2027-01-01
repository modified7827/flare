package data

import (
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// 写入一条测试书签以便 RecordNavHit 的存在性校验通过。
func seedBookmarkForHit(t *testing.T, url string) {
	t.Helper()
	require.NoError(t, os.WriteFile("bookmarks.yml", []byte(`links:
- name: t
  link: `+url+`
`), 0600))
}

func TestRecordNavHitWritesDailyBucket(t *testing.T) {
	t.Chdir(t.TempDir())
	seedBookmarkForHit(t, "https://a.example")
	RecordNavHit("bookmarks", "https://a.example")
	stats := NavStatsFor("bookmarks")
	s := stats["https://a.example"]
	require.Equal(t, 1, s.Count)
	today := time.Now().Unix() / 86400
	require.Equal(t, 1, s.Daily[today], "今天桶应 +1")
	RecordNavHit("bookmarks", "https://a.example")
	stats = NavStatsFor("bookmarks")
	require.Equal(t, 2, stats["https://a.example"].Daily[today])
}

func TestNavStatsForDeepCopiesDaily(t *testing.T) {
	t.Chdir(t.TempDir())
	seedBookmarkForHit(t, "https://a.example")
	RecordNavHit("bookmarks", "https://a.example")
	first := NavStatsFor("bookmarks")
	for d := range first["https://a.example"].Daily {
		first["https://a.example"].Daily[d] = 999
	}
	second := NavStatsFor("bookmarks")
	require.Equal(t, 1, second["https://a.example"].Daily[time.Now().Unix()/86400], "读副本改日桶不得影响后续读取")
}

func TestRecordNavHitMigratesLegacyCount(t *testing.T) {
	t.Chdir(t.TempDir())
	seedBookmarkForHit(t, "https://a.example")
	// 旧格式：无 daily，仅 count/last。
	last := time.Now().Unix() - 5*86400
	require.NoError(t, os.WriteFile("navstats.yml", []byte(`bookmarks:
  "https://a.example":
    count: 7
    last: `+strconv.FormatInt(last, 10)+`
`), 0600))
	RecordNavHit("bookmarks", "https://a.example")
	s := NavStatsFor("bookmarks")["https://a.example"]
	require.Equal(t, 8, s.Count)
	require.Equal(t, 7, s.Daily[last/86400], "旧 Count 迁移为 Last 当天的桶")
	require.Equal(t, 1, s.Daily[time.Now().Unix()/86400], "本次点击记入今天桶")
}

func TestRecordNavHitPrunesOldBuckets(t *testing.T) {
	t.Chdir(t.TempDir())
	seedBookmarkForHit(t, "https://a.example")
	today := time.Now().Unix() / 86400
	require.NoError(t, os.WriteFile("navstats.yml", []byte(`bookmarks:
  "https://a.example":
    count: 3
    daily:
      `+strconv.FormatInt(today-89, 10)+`: 1
      `+strconv.FormatInt(today-90, 10)+`: 1
      `+strconv.FormatInt(today-120, 10)+`: 1
`), 0600))
	RecordNavHit("bookmarks", "https://a.example")
	s := NavStatsFor("bookmarks")["https://a.example"]
	require.Contains(t, s.Daily, today-89, "89 天前桶在 90 天保留期内")
	require.NotContains(t, s.Daily, today-90, "90 天前桶超出保留期应被剪除")
	require.NotContains(t, s.Daily, today-120)
	require.Equal(t, 4, s.Count, "Count 是全周期计数不受剪枝影响")
}
