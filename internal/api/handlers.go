package api

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/define"
	"github.com/modified7827/flare/config/model"
	"github.com/modified7827/flare/internal/bookmarks"
)

// 第三方接入 API（issue #47 类需求）：面向快捷指令、浏览器扩展、AI agent。
// 鉴权一律走令牌头，与 Cookie 会话完全无关，因此天然无 CSRF 面；
// 响应契约对齐 linkding 风格 {ok,data}/{ok:false,error,detail}。

type writeRequest struct {
	URL        string `json:"url"`
	Name       string `json:"name"`
	Title      string `json:"title"` // name 的别名，兼容 linkding 习惯
	Link       string `json:"link"`
	Icon       string `json:"icon"`
	Desc       string `json:"desc"`
	Private    bool   `json:"private"`
	Category   string `json:"category"`
	Collection string `json:"collection"` // bookmarks（默认）| apps
	Strategy   string `json:"strategy"`   // create 用：error（默认）| update | skip
	NewURL     string `json:"new_url"`    // update 用：改地址
}

type batchRequest struct {
	Ops []batchOp `json:"ops"`
}

type batchOp struct {
	Op         string `json:"op"` // create | update | delete | move
	URL        string `json:"url"`
	Name       string `json:"name"`
	Title      string `json:"title"`
	Link       string `json:"link"`
	Icon       string `json:"icon"`
	Desc       string `json:"desc"`
	Private    *bool  `json:"private"`
	Category   string `json:"category"`
	Collection string `json:"collection"`
	NewURL     string `json:"new_url"`
}

func ok(c fiber.Ctx, data any) error {
	return c.JSON(fiber.Map{"ok": true, "data": data})
}

func fail(c fiber.Ctx, status int, code, detail string) error {
	out := fiber.Map{"ok": false, "error": code}
	if detail != "" {
		out["detail"] = detail
	}
	return c.Status(status).JSON(out)
}

// requireToken：开关未启用时不暴露 API 面（404 与未注册同形），
// 令牌不匹配一律 401，不区分「未带」与「错误」。
func requireToken(c fiber.Ctx) error {
	if !enabled() {
		return c.Status(http.StatusNotFound).JSON(fiber.Map{"message": "Not Found"})
	}
	expected, err := resolveToken()
	if err != nil {
		return fail(c, http.StatusInternalServerError, "token_unavailable", err.Error())
	}
	presented := strings.TrimSpace(c.Get("X-API-Token"))
	if presented == "" {
		if h := strings.TrimSpace(c.Get("Authorization")); strings.HasPrefix(h, "Bearer ") {
			presented = strings.TrimSpace(h[len("Bearer "):])
		}
	}
	if !tokenMatch(presented, expected) {
		return fail(c, http.StatusUnauthorized, "unauthorized", "invalid or missing API token")
	}
	return c.Next()
}

func collectionOf(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "bookmarks", "bookmark":
		return "bookmarks", nil
	case "apps", "app", "applications", "application":
		return "apps", nil
	default:
		return "", errors.New("collection 只接受 bookmarks 或 apps")
	}
}

// normalizeURL 校验并补全协议：无 scheme 的地址（含内网 ip:port）自动补 https://。
func normalizeURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("url 不能为空")
	}
	// "192.168.1.1:9000" 会让 url.Parse 报段内冒号错误，按无协议处理统一前缀。
	if !strings.Contains(raw, "://") {
		if u, err := url.Parse(raw); err != nil || u.Scheme == "" {
			raw = "https://" + raw
		}
	}
	return bookmarks.URLKey(raw, true)
}

func itemKey(b model.Bookmark) (string, error) {
	return normalizeURL(b.URL)
}

func findByKey(items []model.Bookmark, key string) int {
	for i, b := range items {
		if k, err := itemKey(b); err == nil && k == key {
			return i
		}
	}
	return -1
}

// ensureCategory 按标题/ID 找分类，找不到则自动创建（对齐导入管线的 import-N 规则）。
func ensureCategory(doc *model.Bookmarks, name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	for _, cat := range doc.Categories {
		if cat.ID == name || cat.Name == name {
			return cat.ID
		}
	}
	ids := map[string]bool{}
	for _, cat := range doc.Categories {
		ids[cat.ID] = true
	}
	var id string
	for n := len(doc.Categories) + 1; ; n++ {
		id = "api-" + itoa(n)
		if !ids[id] {
			break
		}
	}
	doc.Categories = append(doc.Categories, model.Category{ID: id, Name: name})
	return id
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// commitWithRetry：快照→变更→版本校验提交，冲突时重取快照重放（最多 3 次）。
func commitWithRetry(collection string, mutate func(doc *model.Bookmarks) error) error {
	for attempt := 0; attempt < 3; attempt++ {
		doc, version, err := data.BookmarkSnapshot(collection)
		if err != nil {
			return err
		}
		if err = mutate(&doc); err != nil {
			return err
		}
		err = data.CommitBookmarkImportSource(collection, version, doc, nil, "api")
		if errors.Is(err, data.ErrBookmarkConflict) {
			continue
		}
		return err
	}
	return data.ErrBookmarkConflict
}

var errPrivateBlocked = errors.New("免登录模式下不能创建私有条目，请先开启登录")

func rejectPrivateIfNeeded(private bool) error {
	if private && define.AppFlags.DisableLoginMode {
		return errPrivateBlocked
	}
	return nil
}
