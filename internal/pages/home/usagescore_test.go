package home

import (
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/model"
	"github.com/stretchr/testify/require"
)

var usageTestNow = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

func unixDaysAgo(now time.Time, days float64) int64 {
	return now.Add(-time.Duration(days * 24 * float64(time.Hour))).Unix()
}

// dailyAt 构造分布在距今 days 天（整数）的日桶。
func dailyAt(now time.Time, days int64, n int) map[int64]int {
	day := now.Unix()/86400 - days
	return map[int64]int{day: n}
}

func TestWindowCountBoundaries(t *testing.T) {
	for _, window := range []int{7, 30, 90} {
		in := data.NavStat{Daily: dailyAt(usageTestNow, int64(window-1), 5)}
		out := data.NavStat{Daily: dailyAt(usageTestNow, int64(window), 5)}
		require.Equal(t, 5, windowCount(in, window, usageTestNow), "%d 天窗口第 %d 天应在窗口内", window, window-1)
		require.Equal(t, 0, windowCount(out, window, usageTestNow), "%d 天窗口第 %d 天应在窗口外", window, window)
	}
	// 今天的桶总在窗口内。
	today := data.NavStat{Daily: dailyAt(usageTestNow, 0, 3)}
	require.Equal(t, 3, windowCount(today, 7, usageTestNow))
	// 多桶累加。
	multi := data.NavStat{Daily: map[int64]int{
		usageTestNow.Unix()/86400 - 0: 2,
		usageTestNow.Unix()/86400 - 5: 4,
		usageTestNow.Unix()/86400 - 8: 9,
	}}
	require.Equal(t, 6, windowCount(multi, 7, usageTestNow), "7 天窗口只累加 0/5 天两桶")
	require.Equal(t, 15, windowCount(multi, 30, usageTestNow))
}

func TestWindowCountAllUsesLifetimeCount(t *testing.T) {
	// 全部区间直接用 Count，不依赖日桶。
	stat := data.NavStat{Count: 42, Daily: dailyAt(usageTestNow, 0, 1)}
	require.Equal(t, 42, windowCount(stat, 0, usageTestNow))
}

func TestWindowCountLegacyFallback(t *testing.T) {
	// 旧数据（无日桶、Count>0）：视为 Last 当天的一个桶。
	inWindow := data.NavStat{Count: 8, Last: unixDaysAgo(usageTestNow, 20)}
	require.Equal(t, 8, windowCount(inWindow, 30, usageTestNow))
	require.Equal(t, 0, windowCount(inWindow, 7, usageTestNow), "20 天前超出 7 天窗口")
	outWindow := data.NavStat{Count: 8, Last: unixDaysAgo(usageTestNow, 31)}
	require.Equal(t, 0, windowCount(outWindow, 30, usageTestNow), "31 天前超出 30 天窗口")
	// Last 为空无法定位日期 → 窗口内计 0，但「全部」仍有 Count。
	noLast := data.NavStat{Count: 8}
	require.Equal(t, 0, windowCount(noLast, 30, usageTestNow))
	require.Equal(t, 8, windowCount(noLast, 0, usageTestNow))
}

func TestUsageScoreNoCap(t *testing.T) {
	// 不封顶：窗口内 30 次严格高于 20 次。
	at20 := usageScore(data.NavStat{Daily: dailyAt(usageTestNow, 0, 20)}, 30, usageTestNow)
	at30 := usageScore(data.NavStat{Daily: dailyAt(usageTestNow, 0, 30)}, 30, usageTestNow)
	require.Equal(t, 200.0, at20)
	require.Equal(t, 300.0, at30)
	require.Greater(t, at30, at20)
}

func TestUsageScoreHalfLife(t *testing.T) {
	// 时间衰减每 7 天减半：刚点击 120 分，7 天前 60 分，14 天前 30 分。
	fresh := usageScore(data.NavStat{Last: usageTestNow.Unix()}, 30, usageTestNow)
	require.InDelta(t, 120.0, fresh, 0.001)
	week := usageScore(data.NavStat{Last: unixDaysAgo(usageTestNow, 7)}, 30, usageTestNow)
	require.InDelta(t, 60.0, week, 0.001)
	twoWeeks := usageScore(data.NavStat{Last: unixDaysAgo(usageTestNow, 14)}, 30, usageTestNow)
	require.InDelta(t, 30.0, twoWeeks, 0.001)
	// 未来时间（时钟回拨）按 0 天计，不得放大分数。
	future := usageScore(data.NavStat{Last: usageTestNow.Add(time.Hour).Unix()}, 30, usageTestNow)
	require.InDelta(t, 120.0, future, 0.001)
}

func TestUsageOrderRecencyBeatsSlightlyHigherCount(t *testing.T) {
	// 窗口内 9 次但刚点击（90+120=210）应胜过 10 次但 6 天未点（100+120*0.5^(6/7)≈166）。
	stale := data.NavStat{Daily: dailyAt(usageTestNow, 3, 10), Last: unixDaysAgo(usageTestNow, 6)}
	fresh := data.NavStat{Daily: dailyAt(usageTestNow, 0, 9), Last: usageTestNow.Unix()}
	require.True(t, usageOrder("b", "a", fresh, stale, true, true, 30, usageTestNow))
	require.False(t, usageOrder("a", "b", stale, fresh, true, true, 30, usageTestNow))
	// 次数差距拉大后频次取胜：3 次刚点（30+120=150）输给 19 次 6 天前（190+66）。
	few := data.NavStat{Daily: dailyAt(usageTestNow, 0, 3), Last: usageTestNow.Unix()}
	many := data.NavStat{Daily: dailyAt(usageTestNow, 3, 19), Last: unixDaysAgo(usageTestNow, 6)}
	require.True(t, usageOrder("a", "b", many, few, true, true, 30, usageTestNow))
}

func TestUsageOrderTieBreaks(t *testing.T) {
	now := usageTestNow
	daily := dailyAt(now, 0, 5)
	// 同分同时间 → Added 新者在前。
	older := data.NavStat{Daily: daily, Last: now.Unix(), Added: unixDaysAgo(now, 10)}
	newer := data.NavStat{Daily: daily, Last: now.Unix(), Added: unixDaysAgo(now, 2)}
	require.True(t, usageOrder("a", "b", newer, older, true, true, 30, now))
	// 同分同 Added → 名称字典序。
	same := data.NavStat{Daily: daily, Last: now.Unix(), Added: 1000}
	require.True(t, usageOrder("alpha", "beta", same, same, true, true, 30, now))
	require.False(t, usageOrder("beta", "alpha", same, same, true, true, 30, now))
	// 完全一致 → false（相等，稳定排序保持原位）。
	require.False(t, usageOrder("same", "same", same, same, true, true, 30, now))
}

func writeNavStats(t *testing.T, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile("navstats.yml", []byte(content), 0600))
}

func TestSortNavItemsClicksKeepsFileOrderWithoutStats(t *testing.T) {
	t.Chdir(t.TempDir())
	writeNavStats(t, `bookmarks:
  "https://hot.example":
    count: 5
    last: 1000
`)
	items := []model.Bookmark{
		{Name: "Zulu no stats", URL: "https://z.example"},
		{Name: "Hot", URL: "https://hot.example"},
		{Name: "Alpha no stats", URL: "https://a.example"},
		{Name: "Mid no stats", URL: "https://m.example"},
	}
	out := sortNavItems("bookmarks", items, "clicks", 0)
	require.Equal(t, "https://hot.example", out[0].URL, "有统计条目升至最前")
	// 无统计条目保持文件相对顺序，不得按名称字典序重排（Z 在 A 前）。
	require.Equal(t, []model.Bookmark{
		{Name: "Hot", URL: "https://hot.example"},
		{Name: "Zulu no stats", URL: "https://z.example"},
		{Name: "Alpha no stats", URL: "https://a.example"},
		{Name: "Mid no stats", URL: "https://m.example"},
	}, out)
	// 输入不被改写。
	require.Equal(t, "https://z.example", items[0].URL)
}

func TestSortNavItemsClicksWindowExcludesOldBuckets(t *testing.T) {
	// 30 天窗口下：40 天前的旧点击不参与计分——窗口内 2 次的新条目应排在
	// 只有窗口外点击的旧条目之前（旧条目退化为 0 频次，仅靠衰减分）。
	// 注意 sortNavItems 内部使用真实 time.Now()，时间锚点必须相对当前时刻。
	t.Chdir(t.TempDir())
	now := time.Now().Unix()
	old40 := now - 40*86400
	recent := now - 2*86400
	writeNavStats(t, `bookmarks:
  "https://old.example":
    count: 50
    last: `+strconv.FormatInt(old40, 10)+`
    daily:
      `+strconv.FormatInt(old40/86400, 10)+`: 50
  "https://new.example":
    count: 2
    last: `+strconv.FormatInt(recent, 10)+`
    daily:
      `+strconv.FormatInt(recent/86400, 10)+`: 2
`)
	items := []model.Bookmark{
		{Name: "Old", URL: "https://old.example"},
		{Name: "New", URL: "https://new.example"},
	}
	out := sortNavItems("bookmarks", items, "clicks", 30)
	require.Equal(t, "https://new.example", out[0].URL, "窗口外 50 次不计入，窗口内 2 次领先")
	// 全部区间（0）则旧条目凭 Count 反超。
	outAll := sortNavItems("bookmarks", items, "clicks", 0)
	require.Equal(t, "https://old.example", outAll[0].URL, "全部区间使用全周期 Count")
}
