package home

import (
	"errors"
	"net/http"
	"sort"
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/model"
	"github.com/modified7827/flare/internal/auth"
	"github.com/modified7827/flare/internal/bookmarks"
)

// 管理员主页交互端点：拖拽排序与条目删除。
// 鉴权 = Cookie 会话 + CSRF（AuthRequired 已覆盖），写操作再经 AuthorizedWrite
// 串行化。删除走统一提交路径，被移除条目自动进回收站。

const maxNavEntries = 10000

type navGroup struct {
	Category string   `json:"category"`
	URLs     []string `json:"urls"`
}

type navReorderRequest struct {
	Collection string     `json:"collection"`
	Groups     []navGroup `json:"groups"`
}

type navDeleteRequest struct {
	Collection string `json:"collection"`
	URL        string `json:"url"`
}

func validNavCollection(name string) bool {
	return name == "bookmarks" || name == "apps"
}

// navCommitWithRetry 委托数据层通用的乐观锁提交重试。
func navCommitWithRetry(collection string, mutate func(doc *model.Bookmarks) error) error {
	return data.CommitBookmarkMutation(collection, mutate)
}

func reorderNavigation(c fiber.Ctx) error {
	var req navReorderRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(http.StatusBadRequest).SendString("bad_json")
	}
	if !validNavCollection(req.Collection) || len(req.Groups) == 0 || len(req.Groups) > 200 {
		return c.Status(http.StatusBadRequest).SendString("bad_request")
	}
	total := 0
	for _, g := range req.Groups {
		total += len(g.URLs)
	}
	if total == 0 || total > maxNavEntries {
		return c.Status(http.StatusBadRequest).SendString("bad_request")
	}
	err := auth.AuthorizedWrite(c, func() error {
		return navCommitWithRetry(req.Collection, func(doc *model.Bookmarks) error {
			byURL := make(map[string]int, len(doc.Items))
			for i, b := range doc.Items {
				if _, dup := byURL[b.URL]; !dup {
					byURL[b.URL] = i
				}
			}
			validCat := make(map[string]bool, len(doc.Categories))
			for _, cat := range doc.Categories {
				validCat[cat.ID] = true
			}
			seen := make(map[string]bool, len(doc.Items))
			ordered := make([]model.Bookmark, 0, len(doc.Items))
			for _, g := range req.Groups {
				for _, u := range g.URLs {
					if u == "" || seen[u] {
						continue
					}
					idx, ok := byURL[u]
					if !ok {
						continue
					}
					item := doc.Items[idx]
					if req.Collection == "bookmarks" && (g.Category == "" || validCat[g.Category]) {
						item.Category = g.Category
					}
					ordered = append(ordered, item)
					seen[u] = true
				}
			}
			// 未参与渲染的条目（如搜索过滤外的私有项）保留原顺序追加尾部。
			for _, b := range doc.Items {
				if !seen[b.URL] {
					ordered = append(ordered, b)
				}
			}
			doc.Items = ordered
			return nil
		})
	})
	if err != nil {
		return c.Status(http.StatusInternalServerError).SendString("save_failed")
	}
	return c.JSON(fiber.Map{"ok": true})
}

func deleteNavigationItem(c fiber.Ctx) error {
	var req navDeleteRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(http.StatusBadRequest).SendString("bad_json")
	}
	if !validNavCollection(req.Collection) || strings.TrimSpace(req.URL) == "" {
		return c.Status(http.StatusBadRequest).SendString("bad_request")
	}
	err := auth.AuthorizedWrite(c, func() error {
		return navCommitWithRetry(req.Collection, func(doc *model.Bookmarks) error {
			for i, b := range doc.Items {
				if b.URL == req.URL {
					doc.Items = append(doc.Items[:i], doc.Items[i+1:]...)
					return nil
				}
			}
			return errors.New("not_found")
		})
	})
	if err != nil {
		if err.Error() == "not_found" {
			return c.Status(http.StatusNotFound).SendString("not_found")
		}
		return c.Status(http.StatusInternalServerError).SendString("save_failed")
	}
	return c.JSON(fiber.Map{"ok": true})
}

// recordNavHit 记录一次条目点击（GET 安全方法，对所有可见访客生效）。
// 数据层只在 URL 仍属于集合时才计数，非法参数静默忽略。
func recordNavHit(c fiber.Ctx) error {
	data.RecordNavHit(c.Query("c"), c.Query("u"))
	return c.SendStatus(http.StatusNoContent)
}

// sortNavItems 按 NavSort 对渲染用条目排序；返回副本不改写输入。
// 无统计数据的条目视为最旧/最少，按原文件顺序排在尾部。
func sortNavItems(collection string, items []model.Bookmark, mode string) []model.Bookmark {
	if mode != "clicks" && mode != "recent" {
		return items
	}
	stats := data.NavStatsFor(collection)
	if len(stats) == 0 {
		return items
	}
	out := append([]model.Bookmark(nil), items...)
	sort.SliceStable(out, func(i, j int) bool {
		si, sj := stats[out[i].URL], stats[out[j].URL]
		if mode == "clicks" {
			return si.Count > sj.Count
		}
		return si.Added > sj.Added
	})
	return out
}

// reorderCategories 重排书签分组（apps 无分类语义）。order 是分类 ID
// 序列；未提交的分类保持相对顺序追加尾部，伪分组 ""（未分类）不参与。
func reorderCategories(c fiber.Ctx) error {
	var req struct {
		Collection string   `json:"collection"`
		Order      []string `json:"order"`
	}
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(http.StatusBadRequest).SendString("bad_json")
	}
	if req.Collection != "bookmarks" || len(req.Order) == 0 || len(req.Order) > 500 {
		return c.Status(http.StatusBadRequest).SendString("bad_request")
	}
	err := auth.AuthorizedWrite(c, func() error {
		return navCommitWithRetry("bookmarks", func(doc *model.Bookmarks) error {
			byID := make(map[string]model.Category, len(doc.Categories))
			for _, cat := range doc.Categories {
				byID[cat.ID] = cat
			}
			ordered := make([]model.Category, 0, len(doc.Categories))
			used := make(map[string]bool, len(doc.Categories))
			for _, id := range req.Order {
				if id == "" || used[id] {
					continue
				}
				if cat, ok := byID[id]; ok {
					ordered = append(ordered, cat)
					used[id] = true
				}
			}
			for _, cat := range doc.Categories {
				if !used[cat.ID] {
					ordered = append(ordered, cat)
				}
			}
			doc.Categories = ordered
			return nil
		})
	})
	if err != nil {
		return c.Status(http.StatusInternalServerError).SendString("save_failed")
	}
	return c.JSON(fiber.Map{"ok": true})
}

// addNavigationItem 组内快速创建：name+url（自动补 https://，走 URLKey
// 规范校验），书签可落到指定分类。同 URL 已存在时 409 拒绝。
func addNavigationItem(c fiber.Ctx) error {
	var req struct {
		Collection string `json:"collection"`
		Category   string `json:"category"`
		Name       string `json:"name"`
		URL        string `json:"url"`
	}
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(http.StatusBadRequest).SendString("bad_json")
	}
	req.Name = strings.TrimSpace(req.Name)
	req.URL = strings.TrimSpace(req.URL)
	if !validNavCollection(req.Collection) || req.Name == "" || req.URL == "" ||
		len(req.Name) > 200 || len(req.URL) > 2000 || len(req.Category) > 100 {
		return c.Status(http.StatusBadRequest).SendString("bad_request")
	}
	// 与 API normalizeURL 同规则：无 scheme 自动补 https://。
	if !strings.Contains(req.URL, "://") {
		req.URL = "https://" + req.URL
	}
	key, err := bookmarks.URLKey(req.URL, true)
	if err != nil {
		return c.Status(http.StatusBadRequest).SendString("bad_url")
	}
	err = auth.AuthorizedWrite(c, func() error {
		return navCommitWithRetry(req.Collection, func(doc *model.Bookmarks) error {
			for _, b := range doc.Items {
				if b.URL == key {
					return errDuplicate
				}
			}
			catID := ""
			if req.Collection == "bookmarks" && req.Category != "" {
				for _, cat := range doc.Categories {
					if cat.ID == req.Category {
						catID = cat.ID
						break
					}
				}
				if catID == "" {
					return errBadCategory
				}
			}
			doc.Items = append(doc.Items, model.Bookmark{Name: req.Name, URL: key, Category: catID})
			return nil
		})
	})
	if err != nil {
		switch {
		case errors.Is(err, errDuplicate):
			return c.Status(http.StatusConflict).SendString("duplicate")
		case errors.Is(err, errBadCategory):
			return c.Status(http.StatusBadRequest).SendString("bad_category")
		}
		return c.Status(http.StatusInternalServerError).SendString("save_failed")
	}
	return c.JSON(fiber.Map{"ok": true})
}

// togglePrivate 切换条目级私有标记。分类级私有是继承关系（渲染期并入
// bookmark.Private），此端点只写条目自身字段——私有分类下的条目取消
// 条目标记后仍随分类保持私有，语义与编辑器一致。
func togglePrivate(c fiber.Ctx) error {
	var req struct {
		Collection string `json:"collection"`
		URL        string `json:"url"`
		Private    bool   `json:"private"`
	}
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(http.StatusBadRequest).SendString("bad_json")
	}
	if !validNavCollection(req.Collection) || strings.TrimSpace(req.URL) == "" {
		return c.Status(http.StatusBadRequest).SendString("bad_request")
	}
	err := auth.AuthorizedWrite(c, func() error {
		return navCommitWithRetry(req.Collection, func(doc *model.Bookmarks) error {
			for i, b := range doc.Items {
				if b.URL == req.URL {
					doc.Items[i].Private = req.Private
					return nil
				}
			}
			return errors.New("not_found")
		})
	})
	if err != nil {
		if err.Error() == "not_found" {
			return c.Status(http.StatusNotFound).SendString("not_found")
		}
		return c.Status(http.StatusInternalServerError).SendString("save_failed")
	}
	return c.JSON(fiber.Map{"ok": true})
}

var errDuplicate = errors.New("duplicate")
var errBadCategory = errors.New("bad_category")

// navigationCSRF 按需签发管理令牌：主页保持纯读视图不预绑令牌，
// 管理员首次操作时经此端点取 token（服务端按需种 preauth cookie）。
func navigationCSRF(c fiber.Ctx) error {
	return c.JSON(fiber.Map{"token": auth.CSRFToken(c)})
}
