package linkpages

import (
	"html/template"
	"net/http"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/define"
	"github.com/modified7827/flare/internal/auth"
	"github.com/modified7827/flare/internal/dupcheck"
	"github.com/modified7827/flare/internal/i18n"
)

// dupRow 是重复组内一条目的展示行。
type dupRow struct {
	Collection   string
	Index        int
	Name         string
	URL          string
	CategoryName string
	AddedStr     string
	IconHTML     template.HTML
	KeepDefault  bool
}

// dupGroupView 是一组重复条目（精确或疑似）。
type dupGroupView struct {
	Key   string
	Rows  []dupRow
	Count int
}

func pageDuplicates(c fiber.Ctx) error {
	options, err := data.GetAllSettingsOptions()
	if err != nil {
		return c.Status(http.StatusInternalServerError).SendString("config error")
	}
	locale := options.Locale
	if locale == "" {
		locale = "zh"
	}
	m := fiber.Map{
		"Locale":         locale,
		"HTMLLang":       i18n.HTMLLang(locale),
		"ThemeMode":      define.GetThemeMode(),
		"PageAppearance": define.GetAppBodyStyle(),
		"CSRFToken":      auth.CSRFToken(c),
		"Scanned":        c.Query("scan") == "1",
	}
	if c.Query("scan") == "1" {
		// 图标一次性快照
		icons := map[string]map[int]string{}
		for _, collection := range []string{"apps", "bookmarks"} {
			doc, _, err := data.BookmarkSnapshot(collection)
			if err != nil {
				continue
			}
			im := make(map[int]string, len(doc.Items))
			for i, b := range doc.Items {
				im[i] = b.Icon
			}
			icons[collection] = im
		}
		build := func(groups []dupcheck.Group) []dupGroupView {
			out := make([]dupGroupView, 0, len(groups))
			for _, g := range groups {
				view := dupGroupView{Key: g.Key, Count: len(g.Items)}
				for i, it := range g.Items {
					added := ""
					if it.Added > 0 {
						added = time.Unix(it.Added, 0).Format("2006-01-02")
					}
					view.Rows = append(view.Rows, dupRow{
						Collection:   it.Collection,
						Index:        it.Index,
						Name:         it.Name,
						URL:          it.URL,
						CategoryName: it.CategoryName,
						AddedStr:     added,
						IconHTML:     rowIcon(it.Name, icons[it.Collection][it.Index], it.URL),
						KeepDefault:  i == 0, // 组内已按添加时间升序，首位即默认保留
					})
				}
				out = append(out, view)
			}
			return out
		}
		exact := build(dupcheck.ExactGroups())
		suspect := build(dupcheck.SuspectGroups())
		version, err := dataVersion()
		if err != nil {
			return c.Status(http.StatusInternalServerError).SendString("config error")
		}
		m["ExactGroups"] = exact
		m["SuspectGroups"] = suspect
		m["DataVersion"] = version
		redundant := 0
		for _, g := range exact {
			redundant += g.Count - 1
		}
		for _, g := range suspect {
			redundant += g.Count - 1
		}
		m["RedundantCount"] = redundant
	}
	js, hash := renderPageScript(duplicatesPageJS, m)
	m["PageJS"] = js
	if !define.AppFlags.DisableCSP {
		setScriptCSP(c, hash)
	}
	return c.Status(http.StatusOK).Render("duplicates.html", m)
}

// cleanupDuplicates 清理重复冗余：版本核对 + 身份核对 + 每组至少保留一条。
// 组保留约束在删除前重算分组验证——版本一致保证重算结果与页面扫描相同。
func cleanupDuplicates(c fiber.Ctx) error {
	return batchDeleteHandler(c, "duplicate", func(items []deleteItemIdentity) error {
		type key struct {
			Collection string
			Index      int
		}
		removing := make(map[key]bool, len(items))
		for _, it := range items {
			removing[key{it.Collection, it.Index}] = true
		}
		for _, groups := range [][]dupcheck.Group{dupcheck.ExactGroups(), dupcheck.SuspectGroups()} {
			for _, g := range groups {
				kept := 0
				for _, it := range g.Items {
					if !removing[key{it.Collection, it.Index}] {
						kept++
					}
				}
				if kept == 0 {
					return errEmptyGroup
				}
			}
		}
		return nil
	})
}
