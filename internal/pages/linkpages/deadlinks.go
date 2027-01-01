package linkpages

import (
	"html/template"
	"net/http"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/define"
	"github.com/modified7827/flare/internal/auth"
	"github.com/modified7827/flare/internal/i18n"
	"github.com/modified7827/flare/internal/linkcheck"
	"github.com/modified7827/flare/internal/linkcheckui"
)

// deadRow 是失效链接页的展示行。
type deadRow struct {
	Collection   string
	Index        int
	Name         string
	URL          string
	CategoryName string
	Class        string
	Detail       string
	CheckedAt    string
	Dismissed    bool
	IconHTML     template.HTML
	Probe        bool // 内网行：附浏览器侧探测占位
}

func pageDeadlinks(c fiber.Ctx) error {
	options, err := data.GetAllSettingsOptions()
	if err != nil {
		return c.Status(http.StatusInternalServerError).SendString("config error")
	}
	locale := options.Locale
	if locale == "" {
		locale = "zh"
	}
	problems := linkcheck.ProblemItems()
	// 图标一次性从两个集合快照取下，避免逐行重复加载。
	icons := map[string]map[int]string{}
	for _, collection := range []string{"apps", "bookmarks"} {
		doc, _, err := data.BookmarkSnapshot(collection)
		if err != nil {
			continue
		}
		m := make(map[int]string, len(doc.Items))
		for i, b := range doc.Items {
			m[i] = b.Icon
		}
		icons[collection] = m
	}
	counts := map[string]int{
		"all": len(problems), "dead": 0, "suspect": 0, "unknown": 0, "intranet": 0,
	}
	rows := make([]deadRow, 0, len(problems))
	hasIntranet := false
	for _, p := range problems {
		counts[p.Class]++
		intranet := p.Class == linkcheck.ClassIntranet
		if intranet {
			hasIntranet = true
		}
		detail := linkcheck.Describe(p.Code, p.Err)
		// 行宽有限：错误详情截短展示（原文多为 go 网络层长错链），保留开头可辨识部分。
		if runes := []rune(detail); len(runes) > 42 {
			detail = string(runes[:42]) + "…"
		}
		rows = append(rows, deadRow{
			Collection:   p.Collection,
			Index:        p.Index,
			Name:         p.Name,
			URL:          p.URL,
			CategoryName: p.CategoryName,
			Class:        p.Class,
			Detail:       detail,
			CheckedAt:    time.Unix(p.CheckedAt, 0).Format("2006-01-02 15:04"),
			Dismissed:    p.Dismissed,
			IconHTML:     rowIcon(p.Name, icons[p.Collection][p.Index], p.URL),
			Probe:        intranet,
		})
	}
	version, err := dataVersion()
	if err != nil {
		return c.Status(http.StatusInternalServerError).SendString("config error")
	}
	st := linkcheck.Status()
	_, checkable := linkcheck.ItemCount()
	unchecked := linkcheck.UncheckedCount()
	cached := len(data.LinkCheckCache())

	m := fiber.Map{
		"Locale":         locale,
		"HTMLLang":       i18n.HTMLLang(locale),
		"ThemeMode":      define.GetThemeMode(),
		"PageAppearance": define.GetAppBodyStyle(),
		"CSRFToken":      auth.CSRFToken(c),
		"Rows":           rows,
		"Counts":         counts,
		"Total":          len(rows),
		"DataVersion":    version,
		"ScanRunning":    st.Running,
		"ScanDone":       st.Done,
		"ScanTotal":      st.Total,
		"Checkable":      checkable,
		"Unchecked":      unchecked,
		"Cached":         cached,
		"HasIntranet":    hasIntranet,
		"NeverScanned":   cached == 0 && st.DoneAt == 0,
	}
	js, hash := renderPageScript(deadlinksPageJS, m)
	m["PageJS"] = js
	hashes := []string{hash}
	if hasIntranet && !define.AppFlags.DisableCSP {
		hashes = append(hashes, linkcheckui.Hash())
	}
	if !define.AppFlags.DisableCSP {
		setScriptCSP(c, hashes...)
	}
	return c.Status(http.StatusOK).Render("deadlinks.html", m)
}

func startScan(c fiber.Ctx) error {
	if auth.PersistentSecurity(c) && !auth.Revalidate(c) {
		return c.Status(http.StatusUnauthorized).SendString("AUTH_REQUIRED")
	}
	targets, err := linkcheck.CollectTargets()
	if err != nil {
		return c.Status(http.StatusInternalServerError).SendString("config error")
	}
	var req struct {
		Force bool `json:"force"`
	}
	_ = c.Bind().JSON(&req)
	started := linkcheck.Start(targets, req.Force)
	return c.JSON(fiber.Map{"ok": true, "started": started})
}

func cancelScan(c fiber.Ctx) error {
	if auth.PersistentSecurity(c) && !auth.Revalidate(c) {
		return c.Status(http.StatusUnauthorized).SendString("AUTH_REQUIRED")
	}
	linkcheck.Cancel()
	return c.JSON(fiber.Map{"ok": true})
}

func scanStatus(c fiber.Ctx) error {
	st := linkcheck.Status()
	return c.JSON(fiber.Map{
		"running": st.Running,
		"done":    st.Done,
		"total":   st.Total,
	})
}

func dismissEntry(c fiber.Ctx) error {
	if auth.PersistentSecurity(c) && !auth.Revalidate(c) {
		return c.Status(http.StatusUnauthorized).SendString("AUTH_REQUIRED")
	}
	var req struct {
		URL       string `json:"url"`
		Dismissed bool   `json:"dismissed"`
	}
	if err := c.Bind().JSON(&req); err != nil || req.URL == "" {
		return c.Status(http.StatusBadRequest).SendString("bad_request")
	}
	if !data.SetLinkCheckDismissed(req.URL, req.Dismissed) {
		return c.Status(http.StatusNotFound).SendString("not_found")
	}
	return c.JSON(fiber.Map{"ok": true})
}

func deleteDeadlinks(c fiber.Ctx) error {
	return batchDeleteHandler(c, "deadlink", nil)
}
