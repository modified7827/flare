// 重复链接检测：纯本地即时分析，无网络请求
// 设计原则移植自参考实现：规范化保守——宁可漏报不可错杀，用户肉眼复核分组后才清理。
package dupcheck

import (
	"net/url"
	"sort"
	"strings"

	"github.com/modified7827/flare/config/data"
)

// trackingParams 营销归因参数黑名单：不影响页面内容，归一时剔除。
// 刻意保守——非跟踪类查询参数绝不整体删除（大量站点靠它区分内容）。
var trackingParams = map[string]bool{
	"utm_source": true, "utm_medium": true, "utm_campaign": true, "utm_term": true,
	"utm_content": true, "utm_id": true,
	"fbclid": true, "gclid": true, "dclid": true, "msclkid": true, "spm": true,
	"igshid": true, "mc_cid": true, "mc_eid": true, "ref_src": true, "ref_url": true,
}

// NormalizeURL 归一化书签 URL：协议等价（http/https）、www 前缀、hash 锚点、
// 末尾斜杠、跟踪参数、参数顺序全部归一到同一个 key。
// 不归一：路径大小写（技术上敏感）、非跟踪查询参数（保守）。
// 非 http(s) 或解析失败返回空串。
func NormalizeURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return ""
	}
	host := strings.ToLower(u.Host)
	// JS URL 语义：默认端口自动剥除——同一条内容带不带 :80/:443 应归一
	if strings.HasSuffix(host, ":80") && scheme == "http" {
		host = host[:len(host)-3]
	}
	if strings.HasSuffix(host, ":443") && scheme == "https" {
		host = host[:len(host)-4]
	}
	host = strings.TrimPrefix(host, "www.")
	if host == "" {
		return ""
	}
	path := strings.TrimRight(u.EscapedPath(), "/")
	if path == "" {
		path = "/"
	}
	type kv struct{ k, v string }
	var params []kv
	for k, vs := range u.Query() {
		if trackingParams[strings.ToLower(k)] {
			continue
		}
		for _, v := range vs {
			params = append(params, kv{k, v})
		}
	}
	sort.Slice(params, func(i, j int) bool {
		if params[i].k != params[j].k {
			return params[i].k < params[j].k
		}
		return params[i].v < params[j].v
	})
	var sb strings.Builder
	sb.WriteString(host)
	sb.WriteString(path)
	if len(params) > 0 {
		sb.WriteString("?")
		for i, p := range params {
			if i > 0 {
				sb.WriteString("&")
			}
			sb.WriteString(p.k)
			sb.WriteString("=")
			sb.WriteString(p.v)
		}
	}
	return sb.String()
}

// Item 是一条参与重复检测的书签/应用。Index 是条目在集合内的下标——
// 删除身份必须携带它（同 URL 多条时按 URL 删除会错杀）。
type Item struct {
	Collection   string // apps / bookmarks
	Name         string
	URL          string // 原始存储地址
	Index        int
	CategoryName string
	Added        int64 // navstats 添加时间戳，0=未知
	Key          string // 规范化 key
}

// Group 是一组重复条目（同一 key 或疑似同页）。
type Group struct {
	Key   string
	Items []Item
}

// collectItems 从数据层收集全部条目（含私有——清理是管理员动作），附带规范化 key。
// Index 与 linkcheck.CollectTargets 同源：删除端点按下标核对身份。
func collectItems() []Item {
	apps, bookmarks, err := data.LoadNavigationViews(true, true, true, false)
	if err != nil {
		return nil
	}
	var out []Item
	statsApps := data.NavStatsFor("apps")
	for i, b := range apps.Copy().Items {
		key := NormalizeURL(b.URL)
		if key == "" {
			continue
		}
		out = append(out, Item{
			Collection: "apps",
			Name:       b.Name,
			URL:        b.URL,
			Index:      i,
			Added:      statsApps[b.URL].Added,
			Key:        key,
		})
	}
	bm := bookmarks.Copy()
	catNames := make(map[string]string, len(bm.Categories))
	for _, cat := range bm.Categories {
		catNames[cat.ID] = cat.Name
	}
	statsBm := data.NavStatsFor("bookmarks")
	for i, b := range bm.Items {
		key := NormalizeURL(b.URL)
		if key == "" {
			continue
		}
		out = append(out, Item{
			Collection:   "bookmarks",
			Name:         b.Name,
			URL:          b.URL,
			Index:        i,
			CategoryName: catNames[b.Category],
			Added:        statsBm[b.URL].Added,
			Key:          key,
		})
	}
	return out
}

// sortGroupItems 组内排序：添加时间早的在前（最早收藏通常是"正主"，默认保留）；
// 无时间戳（0）排最后，再按集合内下标稳定次序。
func sortGroupItems(items []Item) {
	sort.SliceStable(items, func(i, j int) bool {
		ai, aj := items[i].Added, items[j].Added
		if ai != aj {
			if ai == 0 {
				return false
			}
			if aj == 0 {
				return true
			}
			return ai < aj
		}
		return items[i].Index < items[j].Index
	})
}

// ExactGroups 精确重复：归一化 key 相同且数量 ≥2 的组，按组大小降序。
// 分组仅在同一 collection 内进行（应用与书签同 URL 不算重复）。
func ExactGroups() []Group {
	items := collectItems()
	byColl := map[string]map[string][]Item{}
	for _, it := range items {
		m := byColl[it.Collection]
		if m == nil {
			m = map[string][]Item{}
			byColl[it.Collection] = m
		}
		m[it.Key] = append(m[it.Key], it)
	}
	var out []Group
	for coll, m := range byColl {
		for key, list := range m {
			if len(list) < 2 {
				continue
			}
			sortGroupItems(list)
			out = append(out, Group{Key: coll + "|" + key, Items: list})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if len(out[i].Items) != len(out[j].Items) {
			return len(out[i].Items) > len(out[j].Items)
		}
		return out[i].Key < out[j].Key
	})
	return out
}

func keyWithoutQuery(key string) string {
	if idx := strings.Index(key, "?"); idx >= 0 {
		return key[:idx]
	}
	return key
}

func queryPairs(key string) map[string]bool {
	out := map[string]bool{}
	idx := strings.Index(key, "?")
	if idx < 0 {
		return out
	}
	for _, pair := range strings.Split(key[idx+1:], "&") {
		if pair != "" {
			out[pair] = true
		}
	}
	return out
}

// SuspectGroups 疑似重复：host+path 相同但查询参数不同。
// 两条高精度规则（宁可少报）：
//   A. 一边无查询参数一边有：极可能是同一页
//   B. 至少共享一个相同 param=value：同页不同变体
//   （反面 youtube.com/watch?v=A vs ?v=B 什么都不共享——不命中）
// 已被精确分组命中的 key 不重复出现在疑似区。分组同样仅在同一 collection 内。
func SuspectGroups() []Group {
	items := collectItems()
	// 精确命中的 key（按 collection 区分）
	confirmed := map[string]bool{}
	byCollKey := map[string]map[string]int{}
	for _, it := range items {
		ck := it.Collection + "|" + it.Key
		m := byCollKey[ck]
		if m == nil {
			m = map[string]int{}
			byCollKey[ck] = m
		}
		m[it.Key]++
	}
	for ck, m := range byCollKey {
		for _, n := range m {
			if n >= 2 {
				confirmed[ck] = true
				break
			}
		}
	}
	// 按 collection+bucket(host+path) 分桶
	type entry struct {
		key  string
		item Item
	}
	buckets := map[string][]entry{}
	for _, it := range items {
		ck := it.Collection + "|" + it.Key
		if confirmed[ck] {
			continue
		}
		bk := it.Collection + "|" + keyWithoutQuery(it.Key)
		buckets[bk] = append(buckets[bk], entry{key: it.Key, item: it})
	}
	var out []Group
	for bk, entries := range buckets {
		distinct := map[string]bool{}
		for _, e := range entries {
			distinct[e.key] = true
		}
		if len(distinct) < 2 {
			continue
		}
		hasEmpty := false
		for _, e := range entries {
			if !strings.Contains(e.key, "?") {
				hasEmpty = true
				break
			}
		}
		sharedHit := false
		if !hasEmpty {
		outer:
			for i := 0; i < len(entries); i++ {
				qa := queryPairs(entries[i].key)
				for j := i + 1; j < len(entries); j++ {
					for pair := range queryPairs(entries[j].key) {
						if qa[pair] {
							sharedHit = true
							break outer
						}
					}
				}
			}
		}
		if !hasEmpty && !sharedHit {
			continue
		}
		// 同一 key 只留一个代表
		seen := map[string]bool{}
		var groupItems []Item
		for _, e := range entries {
			if seen[e.key] {
				continue
			}
			seen[e.key] = true
			groupItems = append(groupItems, e.item)
		}
		if len(groupItems) < 2 {
			continue
		}
		sortGroupItems(groupItems)
		out = append(out, Group{Key: bk, Items: groupItems})
	}
	sort.Slice(out, func(i, j int) bool {
		if len(out[i].Items) != len(out[j].Items) {
			return len(out[i].Items) > len(out[j].Items)
		}
		return out[i].Key < out[j].Key
	})
	return out
}
