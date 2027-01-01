package api

import (
	"net/http"

	"github.com/gofiber/fiber/v3"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/define"
)

// listRecycleBin 返回回收站条目，附分类名解析。
func listRecycleBin(c fiber.Ctx) error {
	entries := data.RecycleList()
	// 分类 id → 名称，两个集合各解析一次
	catNames := map[string]string{}
	for _, collection := range []string{"bookmarks", "apps"} {
		doc, _, err := data.BookmarkSnapshot(collection)
		if err != nil {
			continue
		}
		for _, cat := range doc.Categories {
			catNames[collection+"/"+cat.ID] = cat.Name
		}
	}
	out := make([]fiber.Map, 0, len(entries))
	for _, e := range entries {
		item := fiber.Map{
			"id":         e.ID,
			"name":       e.Name,
			"url":        e.URL,
			"collection": e.Collection,
			"private":    e.Private,
			"deleted_at": e.DeletedAt,
		}
		if e.Icon != "" {
			item["icon"] = e.Icon
		}
		if e.Desc != "" {
			item["desc"] = e.Desc
		}
		if e.Category != "" {
			item["category"] = e.Category
			if name, ok := catNames[e.Collection+"/"+e.Category]; ok {
				item["category_name"] = name
			}
		}
		out = append(out, item)
	}
	return ok(c, fiber.Map{"entries": out, "total": len(out)})
}

type recycleIDsRequest struct {
	IDs []string `json:"ids"`
	All bool     `json:"all"`
}

func restoreRecycleBin(c fiber.Ctx) error {
	var req recycleIDsRequest
	if err := readBody(c, &req); err != nil || len(req.IDs) == 0 {
		return fail(c, http.StatusBadRequest, "bad_json", "需要 ids 列表")
	}
	restored, skipped, err := data.RecycleRestore(req.IDs, !define.AppFlags.DisableLoginMode)
	if err != nil {
		return fail(c, http.StatusInternalServerError, "restore_failed", err.Error())
	}
	return ok(c, fiber.Map{"restored": restored, "skipped": skipped})
}

func purgeRecycleBin(c fiber.Ctx) error {
	var req recycleIDsRequest
	if err := readBody(c, &req); err != nil {
		return fail(c, http.StatusBadRequest, "bad_json", err.Error())
	}
	// 清空全部必须显式 all:true，防止空 ids 误解为清空
	if !req.All && len(req.IDs) == 0 {
		return fail(c, http.StatusBadRequest, "bad_json", "需要 ids 列表或 all:true")
	}
	var ids []string
	if !req.All {
		ids = req.IDs
	}
	removed, err := data.RecyclePurge(ids)
	if err != nil {
		return fail(c, http.StatusInternalServerError, "purge_failed", err.Error())
	}
	return ok(c, fiber.Map{"purged": removed})
}
