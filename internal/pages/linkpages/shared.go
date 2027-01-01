// Package linkpages 提供「失效链接」「重复链接」两个独立页：
// 失效检测复用 linkcheck 扫描编排，重复检测纯本地即时分析（dupcheck）。
// 两页共用：身份化批量删除（版本指纹 + 下标/URL/名称三重核对）、
// 动态脚本哈希 CSP、行图标回退链。
package linkpages

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"hash/fnv"
	"html/template"
	"net/http"
	"sort"
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/model"
	"github.com/modified7827/flare/internal/auth"
	"github.com/modified7827/flare/internal/dupcheck"
	"github.com/modified7827/flare/internal/favicon"
	"github.com/modified7827/flare/internal/fn"
	"github.com/modified7827/flare/internal/i18n"
	"github.com/modified7827/flare/internal/linkcheck"
	"github.com/modified7827/flare/internal/resources/mdi"
)

func RegisterRouting(e *fiber.App) {
	e.Get("/deadlinks", auth.AuthRequired, pageDeadlinks)
	e.Post("/deadlinks/scan", auth.AuthRequired, startScan)
	e.Post("/deadlinks/cancel", auth.AuthRequired, cancelScan)
	e.Get("/deadlinks/status", auth.AuthRequired, scanStatus)
	e.Post("/deadlinks/dismiss", auth.AuthRequired, dismissEntry)
	e.Post("/deadlinks/delete", auth.AuthRequired, deleteDeadlinks)
	e.Get("/duplicates", auth.AuthRequired, pageDuplicates)
	e.Post("/duplicates/cleanup", auth.AuthRequired, cleanupDuplicates)
}

// ==================== 版本指纹与身份化删除 ====================

// dataVersion 对当前两个集合的条目序列取指纹：任何增删/改名/换址/重排
// 都会改变它。扫描页把指纹嵌进页面，删除请求带回——不一致即 409 要求重扫。
func dataVersion() (string, error) {
	targets, err := linkcheck.CollectTargets()
	if err != nil {
		return "", err
	}
	h := fnv.New64a()
	for _, t := range targets {
		fmt.Fprintf(h, "%s\x00%d\x00%s\x00%s\x00", t.Collection, t.Index, t.URL, t.Name)
	}
	return fmt.Sprintf("%x", h.Sum64()), nil
}

// deleteItemIdentity 是一条待删条目的身份：下标+URL+名称三重核对。
// 同 URL 多条时按 URL 删除会错杀——这是重复链接场景的硬约束。
type deleteItemIdentity struct {
	Collection string `json:"collection"`
	Index      int    `json:"index"`
	URL        string `json:"url"`
	Name       string `json:"name"`
}

type batchDeleteRequest struct {
	Version string               `json:"version"`
	Items   []deleteItemIdentity `json:"items"`
}

var errVersionConflict = errors.New("version_conflict")
var errIdentityMismatch = errors.New("identity_mismatch")
var errEmptyGroup = errors.New("empty_group")

func validCollection(name string) bool {
	return name == "bookmarks" || name == "apps"
}

// batchDelete 在版本核对通过后按身份删除条目，经统一提交隘口（回收站捕获
// 自动生效，source 透传）。同一集合一次提交完成，下标从大到小删除避免位移。
// 返回实际删除条数。
func batchDelete(version string, items []deleteItemIdentity, source string, extraGuard func() error) (int, error) {
	current, err := dataVersion()
	if err != nil {
		return 0, err
	}
	if version == "" || version != current {
		return 0, errVersionConflict
	}
	if len(items) == 0 || len(items) > 2000 {
		return 0, errors.New("bad_request")
	}
	for _, it := range items {
		if !validCollection(it.Collection) || it.Index < 0 || it.Index > 100000 || it.URL == "" {
			return 0, errors.New("bad_request")
		}
	}
	if extraGuard != nil {
		if err := extraGuard(); err != nil {
			return 0, err
		}
	}
	byColl := map[string][]deleteItemIdentity{}
	for _, it := range items {
		byColl[it.Collection] = append(byColl[it.Collection], it)
	}
	deleted := 0
	for collection, list := range byColl {
		// 下标降序：删除位移不影响尚未处理的更小下标
		sort.Slice(list, func(i, j int) bool { return list[i].Index > list[j].Index })
		err := data.CommitBookmarkMutationSource(collection, func(doc *model.Bookmarks) error {
			remaining := len(doc.Items)
			for _, it := range list {
				if it.Index >= len(doc.Items) {
					return errIdentityMismatch
				}
				got := doc.Items[it.Index]
				if got.URL != it.URL || got.Name != it.Name {
					return errIdentityMismatch
				}
			}
			for _, it := range list {
				doc.Items = append(doc.Items[:it.Index], doc.Items[it.Index+1:]...)
			}
			_ = remaining
			deleted += len(list)
			return nil
		}, source)
		if err != nil {
			return deleted, err
		}
	}
	return deleted, nil
}

// batchDeleteHandler 是两页删除端点的公共骨架。
func batchDeleteHandler(c fiber.Ctx, source string, extraGuard func(items []deleteItemIdentity) error) error {
	if auth.PersistentSecurity(c) && !auth.Revalidate(c) {
		return c.Status(http.StatusUnauthorized).SendString("AUTH_REQUIRED")
	}
	var req batchDeleteRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(http.StatusBadRequest).SendString("bad_json")
	}
	var guard func() error
	if extraGuard != nil {
		guard = func() error { return extraGuard(req.Items) }
	}
	var deleted int
	var err error
	werr := auth.AuthorizedWrite(c, func() error {
		deleted, err = batchDelete(req.Version, req.Items, source, guard)
		return err
	})
	if werr != nil {
		werr = err
	}
	switch {
	case errors.Is(werr, errVersionConflict):
		return c.Status(http.StatusConflict).SendString("version_conflict")
	case errors.Is(werr, errIdentityMismatch):
		return c.Status(http.StatusConflict).SendString("identity_mismatch")
	case errors.Is(werr, errEmptyGroup):
		return c.Status(http.StatusConflict).SendString("empty_group")
	case werr != nil:
		return c.Status(http.StatusInternalServerError).SendString("save_failed")
	}
	return c.JSON(fiber.Map{"ok": true, "deleted": deleted})
}

// ==================== 模板辅助 ====================

// rowIcon 复用主页导航图标的回退链：图片 URL → mdi 名 → favicon 缓存 → 首字母占位。
func rowIcon(name, icon, rawurl string) template.HTML {
	if fn.IsSafeImageURL(icon) {
		return template.HTML(`<img referrerpolicy="no-referrer" src="` + template.HTMLEscapeString(icon) + `"/>`)
	}
	if icon != "" {
		if markup := mdi.GetIconByName(icon); markup != "" {
			return template.HTML(markup)
		}
	}
	if src, ok := favicon.Lookup(fn.NormalizeNavigationURL(rawurl)); ok {
		return template.HTML(`<img referrerpolicy="no-referrer" src="` + template.HTMLEscapeString(src) + `"/>`)
	}
	for _, r := range name {
		if r != ' ' && r != '\t' {
			return template.HTML(`<span class="favicon-fallback" aria-hidden="true">` + strings.ToUpper(string(r)) + `</span>`)
		}
	}
	return ""
}


// renderPageScript 把带模板动作的页面 JS 渲染成最终字节并计算 CSP 哈希。
// 与 linkcheckui 同原理：哈希必须匹配 html/template 处理后的输出字节，
// 因此先在独立模板里执行一遍再哈希。
func renderPageScript(jsTemplate string, data any) (template.JS, string) {
	t := template.Must(template.New("page-script").Funcs(template.FuncMap{
		"T":  i18n.T,
		"Tf": i18n.Tf,
	}).Parse("<script>" + jsTemplate + "</script>"))
	var out strings.Builder
	if err := t.Execute(&out, data); err != nil {
		panic(err)
	}
	js := strings.TrimSuffix(strings.TrimPrefix(out.String(), "<script>"), "</script>")
	// 浏览器 HTML 解析会把脚本文本的 CRLF 归一为 LF——哈希必须按归一后
	// 字节计算，否则 Windows 行尾源文件会让 CSP 拦掉自己的脚本。
	js = strings.ReplaceAll(js, "\r\n", "\n")
	sum := sha256.Sum256([]byte(js))
	return template.JS(js), "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}

// setScriptCSP 输出脚本白名单 CSP（含可选的浏览器侧探测脚本哈希）。
func setScriptCSP(c fiber.Ctx, hashes ...string) {
	c.Set("Content-Security-Policy", "script-src "+strings.Join(hashes, " ")+
		"; script-src-attr 'none'; object-src 'none'; base-uri 'none'; require-trusted-types-for 'script';")
}

// exactGroupKeys 供重复清理守卫复用：集合内分组口径与页面扫描一致。
func exactGroups() []dupcheck.Group  { return dupcheck.ExactGroups() }
func suspectGroups() []dupcheck.Group { return dupcheck.SuspectGroups() }
