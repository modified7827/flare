// Package links 提供「链接」设置页：死链扫描（增量缓存 + 后台并发）与
// 重复条目检查的结果页。删除走统一提交路径，被删条目自动进回收站。
package links

import (
	"html/template"
	"net/http"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/define"
	"github.com/modified7827/flare/config/model"
	"github.com/modified7827/flare/internal/auth"
	"github.com/modified7827/flare/internal/linkcheck"
	"github.com/modified7827/flare/internal/linkcheckui"
	"github.com/modified7827/flare/internal/pool"
	version "github.com/modified7827/flare/third_party/versionkit"
)

func RegisterRouting(e *fiber.App) {
	e.Get(define.SettingPages.Links.Path, auth.AuthRequired, pageLinks)
	e.Post(define.SettingPages.Links.Path+"/scan", auth.AuthRequired, startScan)
	e.Post(define.SettingPages.Links.Path+"/delete", auth.AuthRequired, deleteItem)
}

type deadRow struct {
	Name       string
	URL        string
	Collection string
	Detail     string
	CheckedAt  string
}

type dupGroup struct {
	URL   string
	Items []linkcheck.Target
}

func pageLinks(c fiber.Ctx) error {
	options, err := data.GetAllSettingsOptions()
	if err != nil {
		return c.Status(http.StatusInternalServerError).SendString("config error")
	}
	locale := options.Locale
	if locale == "" {
		locale = "zh"
	}
	isLogined := true
	if !define.AppFlags.DisableLoginMode {
		isLogined = auth.CheckUserIsLogin(c)
	}
	m := pool.GetTemplateMap()
	defer pool.PutTemplateMap(m)
	if auth.PersistentSecurity(c) {
		m["SecurityCSRFToken"] = auth.CSRFToken(c)
	}
	m["Locale"] = locale
	m["DebugMode"] = define.AppFlags.DebugMode
	m["DisableLoginMode"] = define.AppFlags.DisableLoginMode
	m["UserIsLogin"] = isLogined
	m["UserName"] = auth.GetUserName(c)
	m["LoginDate"] = auth.GetUserLoginDate(c)
	m["PageInlineStyle"] = define.GetPageInlineStyle()
	m["ThemeMode"] = define.GetThemeMode()
	m["PageAppearance"] = define.GetAppBodyStyle()
	m["SettingsURI"] = define.RegularPages.Settings.Path
	m["LoginURI"] = define.MiscPages.Login.Path
	m["LogoutURI"] = define.MiscPages.Logout.Path
	m["PageName"] = "Links"
	m["SettingPages"] = define.SettingPages
	m["OptionTitle"] = options.Title
	m["OptionHideVersion"] = options.HideVersion
	if !options.HideVersion {
		m["Version"] = version.Version
		m["BuildDate"] = version.BuildDate
		m["COMMIT"] = version.Commit
	}
	m["OptionFooter"] = template.HTML(options.Footer)

	// 摘要：条目总数、可检查 URL 数、未检查数、死链数、重复组数
	total, checkable := linkcheck.ItemCount()
	m["LinkTotal"] = total
	m["LinkCheckable"] = checkable
	m["LinkUnchecked"] = linkcheck.UncheckedCount()

	cache := data.LinkCheckCache()
	var lastAt int64
	for _, e := range cache {
		if e.At > lastAt {
			lastAt = e.At
		}
	}
	m["LinkCached"] = len(cache)
	if lastAt > 0 {
		m["LinkLastScan"] = time.Unix(lastAt, 0).Format("2006-01-02 15:04")
	}

	st := linkcheck.Status()
	m["ScanRunning"] = st.Running
	m["ScanDone"] = st.Done
	m["ScanTotal"] = st.Total
	m["ScanSkipped"] = st.Skipped
	if st.DoneAt > 0 {
		m["ScanDoneAt"] = time.Unix(st.DoneAt, 0).Format("2006-01-02 15:04")
	}

	// 死链列表：联接当前条目拿名称/集合
	var dead []deadRow
	for _, t := range linkcheck.DeadItems() {
		e, _ := linkcheck.CacheEntryInfo(t.URL)
		dead = append(dead, deadRow{
			Name:       t.Name,
			URL:        t.URL,
			Collection: t.Collection,
			Detail:     linkcheck.Describe(e.Code, e.Err),
			CheckedAt:  time.Unix(e.At, 0).Format("2006-01-02 15:04"),
		})
	}
	m["DeadItems"] = dead
	// 死链计数与列表同源：缓存里可能残留已删除条目的记录，只统计当前仍存在的死链
	m["LinkDeadCount"] = len(dead)

	// 内网地址：服务端探测失败单列出来，由浏览器侧复核（容器/跨网段常见误报）。
	var intranet []deadRow
	for _, t := range linkcheck.IntranetItems() {
		e, _ := linkcheck.CacheEntryInfo(t.URL)
		intranet = append(intranet, deadRow{
			Name:       t.Name,
			URL:        t.URL,
			Collection: t.Collection,
			Detail:     linkcheck.Describe(e.Code, e.Err),
			CheckedAt:  time.Unix(e.At, 0).Format("2006-01-02 15:04"),
		})
	}
	m["IntranetItems"] = intranet
	m["IntranetCount"] = len(intranet)
	if len(intranet) > 0 && !define.AppFlags.DisableCSP {
		c.Set("Content-Security-Policy", "script-src "+linkcheckui.Hash()+
			"; script-src-attr 'none'; object-src 'none'; base-uri 'none'; require-trusted-types-for 'script';")
	}

	// 重复分组
	var dups []dupGroup
	for url, items := range linkcheck.Duplicates() {
		dups = append(dups, dupGroup{URL: url, Items: items})
	}
	m["DupGroups"] = dups
	m["DupCount"] = len(dups)

	m["LinksNotice"] = c.Query("notice")
	return c.Status(http.StatusOK).Render("settings.html", m)
}

var errNotFound = errString("not_found")

type errString string

func (e errString) Error() string { return string(e) }

func startScan(c fiber.Ctx) error {
	if auth.PersistentSecurity(c) && !auth.Revalidate(c) {
		return c.Status(http.StatusUnauthorized).SendString("AUTH_REQUIRED")
	}
	targets, err := linkcheck.CollectTargets()
	if err != nil {
		return c.Status(http.StatusInternalServerError).SendString("config error")
	}
	force := c.FormValue("force") == "1"
	linkcheck.Start(targets, force)
	return c.Redirect().To(define.SettingPages.Links.Path + "?notice=scanning")
}

func deleteItem(c fiber.Ctx) error {
	if auth.PersistentSecurity(c) && !auth.Revalidate(c) {
		return c.Status(http.StatusUnauthorized).SendString("AUTH_REQUIRED")
	}
	collection := c.FormValue("collection")
	url := c.FormValue("url")
	notice := "deleted"
	if collection != "bookmarks" && collection != "apps" || url == "" {
		notice = "error"
	} else {
		err := auth.AuthorizedWrite(c, func() error {
			return data.CommitBookmarkMutation(collection, func(doc *model.Bookmarks) error {
				for i, b := range doc.Items {
					if b.URL == url {
						doc.Items = append(doc.Items[:i], doc.Items[i+1:]...)
						return nil
					}
				}
				return errNotFound
			})
		})
		if err != nil {
			notice = "error"
		}
	}
	return c.Redirect().To(define.SettingPages.Links.Path + "?notice=" + notice)
}
