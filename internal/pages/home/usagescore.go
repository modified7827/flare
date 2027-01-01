package home

import (
	"math"
	"time"

	"github.com/modified7827/flare/config/data"
)

// 使用度评分：统计区间（7/30/90 天或全部）内的点击次数（不封顶，每次 10 分）
// + 最近点击的时间衰减分（120 分起、每 7 天减半）。同时服务于
// NavSort=clicks 排序与「常用书签 Top10」卡片；日桶由数据层固定保留 90 天，
// 区间切换无损。

// unixDayHome 返回时刻所属的 UTC unix 日序号（与数据层桶键一致）。
func unixDayHome(ts int64) int64 {
	return ts / 86400
}

// windowCount 统计区间内的点击次数。windowDays 为 0 表示「全部」，
// 直接使用全周期 Count（不依赖日桶）；否则累加落在 [今天-windowDays+1, 今天]
// 的日桶。无日桶的旧数据（len(Daily)==0 且 Count>0）把 Count 视为
// 「最后点击当天」的一个桶：Last 落在窗口内才计数。
func windowCount(stat data.NavStat, windowDays int, now time.Time) int {
	if windowDays <= 0 {
		return stat.Count
	}
	if len(stat.Daily) == 0 {
		if stat.Count > 0 && stat.Last > 0 {
			today := unixDayHome(now.Unix())
			day := unixDayHome(stat.Last)
			if today-day >= 0 && today-day < int64(windowDays) {
				return stat.Count
			}
		}
		return 0
	}
	today := unixDayHome(now.Unix())
	sum := 0
	for d, n := range stat.Daily {
		if age := today - d; age >= 0 && age < int64(windowDays) {
			sum += n
		}
	}
	return sum
}

// usageScore 纯函数：仅由统计值、区间与当前时刻决定，便于固定时间测试。
func usageScore(stat data.NavStat, windowDays int, now time.Time) float64 {
	score := float64(windowCount(stat, windowDays, now)) * 10
	if stat.Last > 0 {
		ageDays := now.Sub(time.Unix(stat.Last, 0)).Hours() / 24
		if ageDays < 0 {
			ageDays = 0
		}
		score += 120 * math.Pow(0.5, ageDays/7)
	}
	return score
}

// usageOrder 排序谓词：分数降序 → 添加时间降序 → 名称升序。
// 两者均无统计数据时返回 false（相等），配合稳定排序保持文件顺序——
// 无统计条目不参与按名字典序重排。
func usageOrder(nameI, nameJ string, si, sj data.NavStat, hasI, hasJ bool, windowDays int, now time.Time) bool {
	fi, fj := usageScore(si, windowDays, now), usageScore(sj, windowDays, now)
	if fi != fj {
		return fi > fj
	}
	if si.Added != sj.Added {
		return si.Added > sj.Added
	}
	if hasI && hasJ && nameI != nameJ {
		return nameI < nameJ
	}
	return false
}
