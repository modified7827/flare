package home

import (
	"html/template"

	"github.com/modified7827/flare/config/define"
	"github.com/modified7827/flare/config/model"
	"github.com/modified7827/flare/internal/resources/mdi"
)

// GenerateFeaturesTemplate 生成「功能菜单」页的快捷入口卡片网格。
// 该页已从纯帮助页演进为全站功能菜单：导航、编辑、导入导出、设置、AI 集成与反馈。
func GenerateFeaturesTemplate() template.HTML {
	apps := []model.Bookmark{
		{Name: "程序首页", URL: define.RegularPages.Home.Path, Icon: "homeCircle"},
		{Name: "应用页", URL: define.RegularPages.Applications.Path, Icon: "appsBox", Desc: "全部应用入口"},
		{Name: "书签页", URL: define.RegularPages.Bookmarks.Path, Icon: "bookmarkBoxMultiple", Desc: "全部分类书签"},
	}

	if define.AppFlags.EnableEditor {
		apps = append(apps,
			model.Bookmark{Name: "内容编辑", URL: "/editor", Icon: "pencilCircle", Desc: "应用与书签在线编辑"},
			model.Bookmark{Name: "导入导出", URL: "/editor/transfer", Icon: "swapHorizontalCircle", Desc: "书签迁移 / 备份"},
		)
	}

	apps = append(apps, model.Bookmark{Name: "图标挑选", URL: define.RegularPages.Icons.Path, Icon: "heartCircle", Desc: "MDI 图标库"})

	if define.AppFlags.Visibility == "PRIVATE" {
		apps = append(apps, model.Bookmark{Name: "登录管理", URL: "/login", Icon: "login", Desc: "账号登录 / 退出"})
	}

	if define.AppFlags.EnableGuide {
		apps = append(apps, model.Bookmark{Name: "向导页面", URL: define.RegularPages.Guide.Path, Icon: "radioactiveCircleOutline"})
	}

	apps = append(apps, []model.Bookmark{
		{Name: "主题设置", URL: define.SettingPages.Theme.Path, Icon: "starCircle"},
		{Name: "界面设置", URL: define.SettingPages.Appearance.Path, Icon: "leafCircle"},
		{Name: "高级设置", URL: define.SettingPages.Advanced.Path, Icon: "tune", Desc: "布局微调 / 时钟 / 图标缓存"},
		{Name: "AI 集成", URL: define.SettingPages.AI.Path, Icon: "robotOutline", Desc: "第三方 API 与令牌"},
		{Name: "程序版本", URL: define.SettingPages.Others.Path, Icon: "commaCircle"},
		{Name: "问题反馈", URL: "https://github.com/modified7827/flare/issues", Icon: "crownCircle", Desc: "GitHub Issues"},
	}...)

	tpl := ""

	for _, app := range apps {

		desc := ""
		if app.Desc == "" {
			desc = app.URL
		} else {
			desc = app.Desc
		}

		tpl = tpl + `
			<div class="app-container" data-id="` + app.Icon + `">
			<a href="` + app.URL + `" class="app-item" title="` + app.Name + `">
			  <div class="app-icon">` + mdi.GetIconByName(app.Icon) + `</div>
			  <div class="app-text">
				<p class="app-title">` + app.Name + `</p>
				<p class="app-desc">` + desc + `</p>
			  </div>
			</a>
			</div>
			`
	}
	return template.HTML(tpl)
}
