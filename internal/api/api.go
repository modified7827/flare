// Package api 实现第三方接入 HTTP API（/api/*）：面向快捷指令、浏览器扩展、
// AI agent 的书签/应用 CRUD。鉴权为令牌头（X-API-Token 或 Authorization: Bearer），
// 与 Cookie 会话完全无关。写路径复用与编辑器迁移页相同的快照+版本校验原子提交。
package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/model"
	version "github.com/modified7827/flare/third_party/versionkit"
)

// errNoChange 表示本次提交语义上无变更（重复/跳过），不落盘。
var errNoChange = errors.New("no change")
var errNotFound = errors.New("条目不存在")

func RegisterRouting(e *fiber.App) {
	e.Get("/api/health", func(c fiber.Ctx) error {
		return ok(c, fiber.Map{"version": version.Version, "api": enabled()})
	})
	e.Get("/api/skill.zip", serveSkillPack)
	e.Get("/api/bookmarks", requireToken, listItems)
	e.Get("/api/bookmarks/check", requireToken, checkItem)
	e.Get("/api/categories", requireToken, listCategories)
	e.Post("/api/bookmarks", requireToken, createItem)
	e.Patch("/api/bookmarks", requireToken, updateItem)
	e.Delete("/api/bookmarks", requireToken, deleteItem)
	e.Post("/api/bookmarks/move", requireToken, moveItem)
	e.Post("/api/batch", requireToken, batchOps)
	e.Get("/api/recyclebin", requireToken, listRecycleBin)
	e.Post("/api/recyclebin/restore", requireToken, restoreRecycleBin)
	e.Delete("/api/recyclebin", requireToken, purgeRecycleBin)
}

func itemJSON(b model.Bookmark, categories []model.Category) fiber.Map {
	out := fiber.Map{"name": b.Name, "url": b.URL, "private": b.Private}
	if b.Icon != "" {
		out["icon"] = b.Icon
	}
	if b.Desc != "" {
		out["desc"] = b.Desc
	}
	if b.Category != "" {
		out["category"] = b.Category
		for _, cat := range categories {
			if cat.ID == b.Category {
				out["category_name"] = cat.Name
				break
			}
		}
	}
	return out
}

func listItems(c fiber.Ctx) error {
	collection, err := collectionOf(c.Query("collection"))
	if err != nil {
		return fail(c, http.StatusBadRequest, "bad_collection", err.Error())
	}
	doc, _, err := data.BookmarkSnapshot(collection)
	if err != nil {
		return fail(c, http.StatusInternalServerError, "read_failed", err.Error())
	}
	items := make([]fiber.Map, 0, len(doc.Items))
	for _, b := range doc.Items {
		items = append(items, itemJSON(b, doc.Categories))
	}
	return ok(c, fiber.Map{"collection": collection, "items": items})
}

func listCategories(c fiber.Ctx) error {
	doc, _, err := data.BookmarkSnapshot("bookmarks")
	if err != nil {
		return fail(c, http.StatusInternalServerError, "read_failed", err.Error())
	}
	cats := make([]fiber.Map, 0, len(doc.Categories))
	for _, cat := range doc.Categories {
		cats = append(cats, fiber.Map{"id": cat.ID, "name": cat.Name, "private": cat.Private})
	}
	return ok(c, fiber.Map{"categories": cats})
}

func checkItem(c fiber.Ctx) error {
	collection, err := collectionOf(c.Query("collection"))
	if err != nil {
		return fail(c, http.StatusBadRequest, "bad_collection", err.Error())
	}
	key, err := normalizeURL(c.Query("url"))
	if err != nil {
		return fail(c, http.StatusBadRequest, "bad_url", err.Error())
	}
	doc, _, err := data.BookmarkSnapshot(collection)
	if err != nil {
		return fail(c, http.StatusInternalServerError, "read_failed", err.Error())
	}
	if idx := findByKey(doc.Items, key); idx >= 0 {
		return ok(c, fiber.Map{"exists": true, "item": itemJSON(doc.Items[idx], doc.Categories)})
	}
	return ok(c, fiber.Map{"exists": false})
}

type createOutcome struct {
	action  string // added | updated | skipped | duplicate
	message string
}

// applyCreate 在 doc 上执行单条新增；返回动作与错误（error 视为整请求失败）。
func applyCreate(doc *model.Bookmarks, collection string, req writeRequest) (createOutcome, error) {
	key, err := normalizeURL(req.URL)
	if err != nil {
		return createOutcome{}, err
	}
	if err := rejectPrivateIfNeeded(req.Private); err != nil {
		return createOutcome{}, err
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = strings.TrimSpace(req.Title)
	}
	if name == "" {
		name = req.URL
	}
	category := ""
	if collection == "bookmarks" && req.Category != "" {
		category = ensureCategory(doc, req.Category)
	}
	b := model.Bookmark{Name: name, URL: key, Icon: strings.TrimSpace(req.Icon), Desc: strings.TrimSpace(req.Desc), Private: req.Private, Category: category}
	if idx := findByKey(doc.Items, key); idx >= 0 {
		switch req.Strategy {
		case "update":
			dest := doc.Items[idx]
			dest.Name = name
			if b.Icon != "" {
				dest.Icon = b.Icon
			}
			if b.Desc != "" {
				dest.Desc = b.Desc
			}
			if category != "" {
				dest.Category = category
			}
			// 与导入管线一致：合并不削弱已存在的 private 标记
			dest.Private = dest.Private || b.Private
			doc.Items[idx] = dest
			return createOutcome{action: "updated"}, nil
		case "skip":
			return createOutcome{action: "skipped"}, nil
		default:
			return createOutcome{action: "duplicate", message: "相同 URL 已存在，strategy=update 可覆盖"}, nil
		}
	}
	doc.Items = append(doc.Items, b)
	return createOutcome{action: "added"}, nil
}

func readBody(c fiber.Ctx, dst any) error {
	raw := c.Body()
	if len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, dst)
}

func createItem(c fiber.Ctx) error {
	var req writeRequest
	if err := readBody(c, &req); err != nil {
		return fail(c, http.StatusBadRequest, "bad_json", err.Error())
	}
	collection, err := collectionOf(req.Collection)
	if err != nil {
		return fail(c, http.StatusBadRequest, "bad_collection", err.Error())
	}
	var outcome createOutcome
	err = commitWithRetry(collection, func(doc *model.Bookmarks) error {
		var e error
		outcome, e = applyCreate(doc, collection, req)
		if e != nil {
			return e
		}
		if outcome.action == "duplicate" || outcome.action == "skipped" {
			// 无需写盘：duplicate 由上层转 409，skipped 幂等返回
			return errNoChange
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, errNoChange) {
			if outcome.action == "duplicate" {
				return fail(c, http.StatusConflict, "duplicate", outcome.message)
			}
			return ok(c, fiber.Map{"action": "skipped"})
		}
		if errors.Is(err, errPrivateBlocked) {
			return fail(c, http.StatusConflict, "private_blocked", err.Error())
		}
		return fail(c, http.StatusBadRequest, "create_failed", err.Error())
	}
	return c.Status(http.StatusCreated).JSON(fiber.Map{"ok": true, "data": fiber.Map{"action": outcome.action, "collection": collection, "url": req.URL}})
}

// applyUpdate 按 URL 定位并更新字段；只允许把 private 从 false 提到 true。
func applyUpdate(doc *model.Bookmarks, collection string, req writeRequest) error {
	key, err := normalizeURL(req.URL)
	if err != nil {
		return err
	}
	idx := findByKey(doc.Items, key)
	if idx < 0 {
		return errNotFound
	}
	dest := &doc.Items[idx]
	if req.NewURL != "" {
		newKey, e := normalizeURL(req.NewURL)
		if e != nil {
			return e
		}
		if j := findByKey(doc.Items, newKey); j >= 0 && j != idx {
			return errors.New("目标 URL 与其他条目冲突")
		}
		dest.URL = newKey
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = strings.TrimSpace(req.Title)
	}
	if name != "" {
		dest.Name = name
	}
	if req.Icon != "" {
		dest.Icon = strings.TrimSpace(req.Icon)
	}
	if req.Desc != "" {
		dest.Desc = strings.TrimSpace(req.Desc)
	}
	if req.Category != "" && collection == "bookmarks" {
		dest.Category = ensureCategory(doc, req.Category)
	}
	if req.Private {
		if err := rejectPrivateIfNeeded(true); err != nil {
			return err
		}
		dest.Private = true
	}
	return nil
}

func updateItem(c fiber.Ctx) error {
	var req writeRequest
	if err := readBody(c, &req); err != nil {
		return fail(c, http.StatusBadRequest, "bad_json", err.Error())
	}
	collection, err := collectionOf(req.Collection)
	if err != nil {
		return fail(c, http.StatusBadRequest, "bad_collection", err.Error())
	}
	err = commitWithRetry(collection, func(doc *model.Bookmarks) error {
		return applyUpdate(doc, collection, req)
	})
	return mutationResult(c, err, fiber.Map{"action": "updated"})
}

// applyDelete 按 URL 删除条目，返回是否真的删到了。
func applyDelete(doc *model.Bookmarks, rawURL string) error {
	key, err := normalizeURL(rawURL)
	if err != nil {
		return err
	}
	idx := findByKey(doc.Items, key)
	if idx < 0 {
		return errNotFound
	}
	doc.Items = append(doc.Items[:idx], doc.Items[idx+1:]...)
	return nil
}

func deleteItem(c fiber.Ctx) error {
	var req writeRequest
	if err := readBody(c, &req); err != nil {
		return fail(c, http.StatusBadRequest, "bad_json", err.Error())
	}
	if req.URL == "" {
		req.URL = c.Query("url")
	}
	collectionRaw := req.Collection
	if collectionRaw == "" {
		collectionRaw = c.Query("collection")
	}
	collection, err := collectionOf(collectionRaw)
	if err != nil {
		return fail(c, http.StatusBadRequest, "bad_collection", err.Error())
	}
	err = commitWithRetry(collection, func(doc *model.Bookmarks) error {
		return applyDelete(doc, req.URL)
	})
	return mutationResult(c, err, fiber.Map{"action": "deleted"})
}

// applyMove 改分类；category 为空字符串表示移出分类。apps 集合不接受 category。
func applyMove(doc *model.Bookmarks, collection, rawURL, category string) error {
	if collection == "apps" {
		return errors.New("apps 集合无分类")
	}
	key, err := normalizeURL(rawURL)
	if err != nil {
		return err
	}
	idx := findByKey(doc.Items, key)
	if idx < 0 {
		return errNotFound
	}
	doc.Items[idx].Category = ensureCategory(doc, category)
	return nil
}

func moveItem(c fiber.Ctx) error {
	var req writeRequest
	if err := readBody(c, &req); err != nil {
		return fail(c, http.StatusBadRequest, "bad_json", err.Error())
	}
	collection, err := collectionOf(req.Collection)
	if err != nil {
		return fail(c, http.StatusBadRequest, "bad_collection", err.Error())
	}
	err = commitWithRetry(collection, func(doc *model.Bookmarks) error {
		return applyMove(doc, collection, req.URL, req.Category)
	})
	return mutationResult(c, err, fiber.Map{"action": "moved"})
}

func batchOps(c fiber.Ctx) error {
	var req batchRequest
	if err := readBody(c, &req); err != nil || len(req.Ops) == 0 {
		return fail(c, http.StatusBadRequest, "bad_json", "ops 不能为空")
	}
	if len(req.Ops) > 500 {
		return fail(c, http.StatusBadRequest, "too_many_ops", "单次最多 500 个操作")
	}
	// 逐项执行、逐项记录；失败项不影响其他项落盘。
	results := make([]fiber.Map, 0, len(req.Ops))
	for i, op := range req.Ops {
		entry := fiber.Map{"index": i, "op": op.Op}
		if err := runBatchOp(op); err != nil {
			entry["ok"] = false
			entry["error"] = err.Error()
		} else {
			entry["ok"] = true
		}
		results = append(results, entry)
	}
	return ok(c, fiber.Map{"results": results})
}

func runBatchOp(op batchOp) error {
	collection, err := collectionOf(op.Collection)
	if err != nil {
		return err
	}
	wr := writeRequest{URL: op.URL, Name: op.Name, Title: op.Title, Link: op.Link, Icon: op.Icon, Desc: op.Desc, Category: op.Category, NewURL: op.NewURL}
	if op.Private != nil {
		wr.Private = *op.Private
	}
	switch strings.ToLower(op.Op) {
	case "create", "add":
		wr.Strategy = "update"
		if err := commitWithRetry(collection, func(doc *model.Bookmarks) error {
			outcome, e := applyCreate(doc, collection, wr)
			if e != nil {
				return e
			}
			if outcome.action == "duplicate" || outcome.action == "skipped" {
				return errNoChange
			}
			return nil
		}); errors.Is(err, errNoChange) {
			return nil
		} else {
			return err
		}
	case "update":
		return commitWithRetry(collection, func(doc *model.Bookmarks) error {
			return applyUpdate(doc, collection, wr)
		})
	case "delete":
		return commitWithRetry(collection, func(doc *model.Bookmarks) error {
			return applyDelete(doc, wr.URL)
		})
	case "move":
		return commitWithRetry(collection, func(doc *model.Bookmarks) error {
			return applyMove(doc, collection, wr.URL, wr.Category)
		})
	default:
		return errors.New("op 必须是 create|update|delete|move")
	}
}

func mutationResult(c fiber.Ctx, err error, payload fiber.Map) error {
	switch {
	case err == nil:
		return ok(c, payload)
	case errors.Is(err, errNotFound):
		return fail(c, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, errPrivateBlocked):
		return fail(c, http.StatusConflict, "private_blocked", err.Error())
	case errors.Is(err, data.ErrBookmarkConflict):
		return fail(c, http.StatusConflict, "conflict", "数据被并发修改，请重试")
	case errors.Is(err, errNoChange):
		return ok(c, fiber.Map{"action": "skipped"})
	default:
		return fail(c, http.StatusBadRequest, "failed", err.Error())
	}
}
