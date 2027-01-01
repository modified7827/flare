package define

import (
	"github.com/modified7827/flare/config/model"
)

func getRegularPages() model.RouteMaps {
	return model.RouteMaps{
		// 应用首页
		Home: model.Page{
			Name:  "Home",
			Title: "Home",
			Path:  "/",
		},
		// 设置页面
		Settings: model.Page{
			Name:  "Settings",
			Title: "Settings",
			Path:  "/settings",
		},
		// 应用页面
		Applications: model.Page{
			Name:  "Applications",
			Title: "Applications",
			Path:  "/applications",
		},
		// 书签页面
		Bookmarks: model.Page{
			Name:  "Bookmarks",
			Title: "Bookmarks",
			Path:  "/bookmarks",
		},
		// 帮助页面
		Help: model.Page{
			Name:  "Help",
			Title: "Help",
			Path:  "/help",
		},
		Features: model.Page{
			Name:  "Features",
			Title: "功能菜单",
			Path:  "/features",
		},
		// 使用向导
		Guide: model.Page{
			Name:  "Guide",
			Title: "Guide",
			Path:  "/guide",
		},
		// 使用向导
		Editor: model.Page{
			Name:  "Editor",
			Title: "Editor",
			Path:  "/editor",
		},
		// MDI
		Icons: model.Page{
			Name:  "Icons",
			Title: "MDI",
			Path:  "/icons",
		},
	}
}

var RegularPages = getRegularPages()

func getSettingPages() model.RouteMaps {
	return model.RouteMaps{
		Theme: model.Page{
			Name:  "Theme",
			Title: "主题",
			Path:  "/settings/theme",
		},
		Appearance: model.Page{
			Name:  "Appearance",
			Title: "外观",
			Path:  "/settings/appearance",
		},

		Advanced: model.Page{
			Name:  "Advanced",
			Title: "高级",
			Path:  "/settings/advanced",
		},

		SettingsHome: model.Page{
			Name:  "SettingsHome",
			Title: "首页内容",
			Path:  "/settings/home",
		},

		SettingsLayout: model.Page{
			Name:  "SettingsLayout",
			Title: "书签布局",
			Path:  "/settings/layout",
		},

		SettingsBehavior: model.Page{
			Name:  "SettingsBehavior",
			Title: "操作习惯",
			Path:  "/settings/behavior",
		},

		SettingsIcons: model.Page{
			Name:  "SettingsIcons",
			Title: "图标",
			Path:  "/settings/icons",
		},

		Links: model.Page{
			Name:  "Links",
			Title: "链接",
			Path:  "/settings/links",
		},

		AI: model.Page{
			Name:  "AI",
			Title: "AI 集成",
			Path:  "/settings/ai",
		},

		Account: model.Page{
			Name:  "Account",
			Title: "账号",
			Path:  "/settings/account",
		},

		Others: model.Page{
			Name:  "Others",
			Title: "其他",
			Path:  "/settings/application",
		},
	}
}

var SettingPages = getSettingPages()

func getSettingAPIs() model.RouteMaps {
	return model.RouteMaps{}
}

var SettingPagesAPI = getSettingAPIs()

func getMiscPages() model.RouteMaps {
	return model.RouteMaps{
		HealthCheck: model.API{
			Name: "HealthCheck",
			Path: "/ping",
		},

		RedirHome: model.Page{
			Title: "正在跳转...",
			Name:  "Redir",
			Path:  "/redir",
		},
		RedirHelper: model.API{
			Name: "RedirHelper",
			Path: "/redir/url",
		},

		Login: model.API{
			Name: "Login",
			Path: "/login",
		},
		Logout: model.API{
			Name: "Logout",
			Path: "/logout",
		},
	}
}

var MiscPages = getMiscPages()
