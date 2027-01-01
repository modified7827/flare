// Package recyclebin 提供独立「回收站」页：来源筛选、批量恢复/清除、
// 手动定期清理。删除捕获与存储见 config/data/recyclebin.go。
package recyclebin

import (
	"html/template"
	"net/http"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/define"
	"github.com/modified7827/flare/config/model"
	"github.com/modified7827/flare/internal/auth"
	"github.com/modified7827/flare/internal/favicon"
	"github.com/modified7827/flare/internal/i18n"
	"github.com/modified7827/flare/internal/resources/mdi"
	fn "github.com/modified7827/flare/internal/fn"
)

// binEntry 是模板行视图：图标/时间/来源标签均在服务端渲染好。
type binEntry struct {
	ID           string
	Name         string
	URL          string
	IconHTML     template.HTML
	Collection   string
	CategoryName string
	Source       string
	TimeStr      string
	RelativeStr  string
}

func RegisterRouting(e *fiber.App) {
	e.Get("/recyclebin", auth.AuthRequired, pageBin)
	e.Post("/recyclebin/restore", auth.AuthRequired, restoreEntries)
	e.Post("/recyclebin/purge", auth.AuthRequired, purgeEntries)
}

func entrySource(e model.RecycleEntry) string {
	if e.Source == "" {
		return "manual"
	}
	return e.Source
}

// entryIcon 复用主页导航图标的回退链：图片 URL → mdi 名 →  favicon 缓存 → 首字母占位。
func entryIcon(e model.RecycleEntry) template.HTML {
	if fn.IsSafeImageURL(e.Icon) {
		return template.HTML(`<img referrerpolicy="no-referrer" src="` + template.HTMLEscapeString(e.Icon) + `"/>`)
	}
	if e.Icon != "" {
		if markup := mdi.GetIconByName(e.Icon); markup != "" {
			return template.HTML(markup)
		}
	}
	if !e.Private {
		if src, ok := favicon.Lookup(fn.NormalizeNavigationURL(e.URL)); ok {
			return template.HTML(`<img referrerpolicy="no-referrer" src="` + template.HTMLEscapeString(src) + `"/>`)
		}
	}
	for _, r := range e.Name {
		if r != ' ' && r != '\t' {
			return template.HTML(`<span class="favicon-fallback" aria-hidden="true">` + strings.ToUpper(string(r)) + `</span>`)
		}
	}
	return ""
}

func relativeTime(ts int64, locale string) string {
	diff := time.Since(time.Unix(ts, 0))
	minute, hour, day := time.Minute, time.Hour, 24*time.Hour
	switch {
	case diff < minute:
		return i18n.T(locale, "recyclebin_just_now")
	case diff < hour:
		return i18n.Tf(locale, "recyclebin_minutes_ago", int(diff/minute))
	case diff < day:
		return i18n.Tf(locale, "recyclebin_hours_ago", int(diff/hour))
	case diff < 30*day:
		return i18n.Tf(locale, "recyclebin_days_ago", int(diff/day))
	case diff < 365*day:
		return i18n.Tf(locale, "recyclebin_months_ago", int(diff/(30*day)))
	default:
		return i18n.Tf(locale, "recyclebin_years_ago", int(diff/(365*day)))
	}
}

func pageBin(c fiber.Ctx) error {
	options, err := data.GetAllSettingsOptions()
	if err != nil {
		return c.Status(http.StatusInternalServerError).SendString("config error")
	}
	locale := options.Locale
	if locale == "" {
		locale = "zh"
	}
	entries := data.RecycleList()
	counts := map[string]int{"all": len(entries), "manual": 0, "deadlink": 0, "api": 0, "import": 0, "duplicate": 0}
	rows := make([]binEntry, 0, len(entries))
	for _, e := range entries {
		source := entrySource(e)
		counts[source]++
		rows = append(rows, binEntry{
			ID:           e.ID,
			Name:         e.Name,
			URL:          e.URL,
			IconHTML:     entryIcon(e),
			Collection:   e.Collection,
			CategoryName: e.CategoryName,
			Source:       source,
			TimeStr:      time.Unix(e.DeletedAt, 0).Format("2006-01-02 15:04"),
			RelativeStr:  relativeTime(e.DeletedAt, locale),
		})
	}
	m := fiber.Map{
		"Locale":         locale,
		"HTMLLang":       i18n.HTMLLang(locale),
		"ThemeMode":      define.GetThemeMode(),
		"PageAppearance": define.GetAppBodyStyle(),
		"CSRFToken":      auth.CSRFToken(c),
		"Entries":        rows,
		"Counts":         counts,
		"Total":          len(entries),
		"Notice":         c.Query("notice"),
		"NoticeCount":    c.Query("n"),
		"DisableLogin":   define.AppFlags.DisableLoginMode,
		"HasPrivate":     hasPrivate(entries),
	}
	return c.Status(http.StatusOK).Render("recyclebin.html", m)
}

func hasPrivate(entries []model.RecycleEntry) bool {
	for _, e := range entries {
		if e.Private {
			return true
		}
	}
	return false
}

type binActionRequest struct {
	IDs           []string `json:"ids"`
	All           bool     `json:"all"`
	OlderThanDays int      `json:"older_than_days"`
}

func restoreEntries(c fiber.Ctx) error {
	if auth.PersistentSecurity(c) && !auth.Revalidate(c) {
		return c.Status(http.StatusUnauthorized).SendString("AUTH_REQUIRED")
	}
	var req binActionRequest
	if err := c.Bind().JSON(&req); err != nil || len(req.IDs) == 0 {
		return c.Status(http.StatusBadRequest).SendString("bad_request")
	}
	var restored, skipped int
	err := auth.AuthorizedWrite(c, func() error {
		var e error
		restored, skipped, e = data.RecycleRestore(req.IDs, !define.AppFlags.DisableLoginMode)
		return e
	})
	if err != nil {
		return c.Status(http.StatusInternalServerError).SendString("save_failed")
	}
	return c.JSON(fiber.Map{"ok": true, "restored": restored, "skipped": skipped})
}

func purgeEntries(c fiber.Ctx) error {
	if auth.PersistentSecurity(c) && !auth.Revalidate(c) {
		return c.Status(http.StatusUnauthorized).SendString("AUTH_REQUIRED")
	}
	var req binActionRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(http.StatusBadRequest).SendString("bad_request")
	}
	var removed int
	err := auth.AuthorizedWrite(c, func() error {
		var e error
		switch {
		case req.All:
			removed, e = data.RecyclePurge(nil)
		case req.OlderThanDays > 0:
			if req.OlderThanDays > 3650 {
				return fiber.NewError(http.StatusBadRequest, "bad_days")
			}
			removed, e = data.RecyclePurgeOlderThan(req.OlderThanDays)
		case len(req.IDs) > 0:
			removed, e = data.RecyclePurge(req.IDs)
		default:
			return fiber.NewError(http.StatusBadRequest, "bad_request")
		}
		return e
	})
	if err != nil {
		if fe, ok := err.(*fiber.Error); ok {
			return c.Status(fe.Code).SendString(fe.Message)
		}
		return c.Status(http.StatusInternalServerError).SendString("save_failed")
	}
	return c.JSON(fiber.Map{"ok": true, "removed": removed})
}
