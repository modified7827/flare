package home

import (
	"html/template"
	"strings"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/define"
	"github.com/modified7827/flare/config/model"
	"github.com/modified7827/flare/internal/i18n"
	"github.com/modified7827/flare/internal/resources/mdi"
	version "github.com/modified7827/flare/third_party/versionkit"
)

// featureGroup 功能菜单分组：导航 / 管理 / 设置。
type featureGroup struct {
	Title string
	Items []model.Bookmark
}

// GenerateFeaturesTemplate 生成「功能菜单」页的分组快捷入口卡片网格。
// 设置中心已拆分为独立页，全部从本菜单进入；页脚行给出版本与反馈入口。
func GenerateFeaturesTemplate() template.HTML {
	locale := "zh"
	hideVersion := false
	if options, err := data.GetAllSettingsOptions(); err == nil {
		if options.Locale != "" {
			locale = options.Locale
		}
		hideVersion = options.HideVersion
	}
	t := func(key string) string { return i18n.T(locale, key) }

	nav := []model.Bookmark{
		{Name: t("features_nav_home"), URL: define.RegularPages.Home.Path, Icon: "homeCircle"},
		{Name: t("features_nav_apps"), URL: define.RegularPages.Applications.Path, Icon: "appsBox", Desc: t("features_nav_apps_desc")},
		{Name: t("features_nav_bookmarks"), URL: define.RegularPages.Bookmarks.Path, Icon: "bookmarkBoxMultiple", Desc: t("features_nav_bookmarks_desc")},
		model.Bookmark{Name: t("features_nav_icons"), URL: define.RegularPages.Icons.Path, Icon: "heartCircle", Desc: t("features_nav_icons_desc")},
	}

	manage := []model.Bookmark{}
	if define.AppFlags.EnableEditor {
		manage = append(manage,
			model.Bookmark{Name: t("features_manage_editor"), URL: "/editor", Icon: "pencilCircle", Desc: t("features_manage_editor_desc")},
			model.Bookmark{Name: t("features_manage_transfer"), URL: "/transfer", Icon: "swapHorizontalCircle", Desc: t("features_manage_transfer_desc")},
		)
	}
	manage = append(manage,
		model.Bookmark{Name: t("features_manage_recyclebin"), URL: "/recyclebin", Icon: "trashcanoutline", Desc: t("features_manage_recyclebin_desc")},
		model.Bookmark{Name: t("features_manage_deadlinks"), URL: "/deadlinks", Icon: "linkCircle", Desc: t("features_manage_deadlinks_desc")},
		model.Bookmark{Name: t("features_manage_duplicates"), URL: "/duplicates", Icon: "linkCircle", Desc: t("features_manage_duplicates_desc")},
	)
	if define.AppFlags.Visibility == "PRIVATE" {
		manage = append(manage, model.Bookmark{Name: t("features_manage_login"), URL: "/login", Icon: "login", Desc: t("features_manage_login_desc")})
	}

	settings := []model.Bookmark{
		{Name: t("settings_page_appearance"), URL: define.SettingPages.Appearance.Path, Icon: "starCircle", Desc: t("features_settings_appearance_desc")},
		{Name: t("settings_page_home"), URL: define.SettingPages.SettingsHome.Path, Icon: "homeCircle", Desc: t("features_settings_home_desc")},
		{Name: t("settings_page_layout"), URL: define.SettingPages.SettingsLayout.Path, Icon: "leafCircle", Desc: t("features_settings_layout_desc")},
		{Name: t("settings_page_behavior"), URL: define.SettingPages.SettingsBehavior.Path, Icon: "tune", Desc: t("features_settings_behavior_desc")},
		{Name: t("settings_page_icons"), URL: define.SettingPages.SettingsIcons.Path, Icon: "heartCircle", Desc: t("features_settings_icons_desc")},
		{Name: t("settings_page_account"), URL: define.SettingPages.Account.Path, Icon: "accountCircle", Desc: t("features_settings_account_desc")},
		{Name: t("settings_page_ai"), URL: define.SettingPages.AI.Path, Icon: "robotOutline", Desc: t("features_settings_ai_desc")},
	}

	help := []model.Bookmark{}
	if define.AppFlags.EnableGuide {
		help = append(help, model.Bookmark{Name: t("features_nav_guide"), URL: define.RegularPages.Guide.Path, Icon: "radioactiveCircleOutline", Desc: t("features_help_guide_desc")})
	}
	help = append(help, model.Bookmark{Name: t("features_feedback"), URL: "https://github.com/modified7827/flare/issues", Icon: "github", Desc: t("features_feedback_desc")})
	if !hideVersion {
		help = append(help, model.Bookmark{Name: t("version"), URL: define.SettingPages.Others.Path, Icon: "helpCircle", Desc: "v" + version.Version})
	}

	groups := []featureGroup{
		{Title: t("features_group_nav"), Items: nav},
		{Title: t("features_group_manage"), Items: manage},
		{Title: t("features_group_settings"), Items: settings},
		{Title: t("features_group_help"), Items: help},
	}

	tpl := ""
	for _, group := range groups {
		tpl += `<h2 class="features-group-title">` + group.Title + `</h2><div class="features-group-grid">`
		for _, app := range group.Items {
			desc := app.Desc
			external := ""
			if strings.HasPrefix(app.URL, "http") {
				external = ` target="_blank" rel="noopener"`
			}
			tpl += `
			<div class="app-container" data-id="` + app.Icon + `">
			<a href="` + app.URL + `" class="app-item" title="` + app.Name + `"` + external + `>
			  <div class="app-icon">` + mdi.GetIconByName(app.Icon) + `</div>
			  <div class="app-text">
				<p class="app-title">` + app.Name + `</p>
				<p class="app-desc">` + desc + `</p>
			  </div>
			</a>
			</div>
			`
		}
		tpl += `</div>`
	}

	return template.HTML(tpl)
}
