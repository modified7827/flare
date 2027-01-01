package appearance

import (
	"net/http"

	"github.com/gofiber/fiber/v3"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/define"
	"github.com/modified7827/flare/config/model"
	"github.com/modified7827/flare/internal/formvalue"
)

// updateBehaviorOptions 保存「操作习惯」页字段：应用/书签打开方式（同步存量
// 布尔）、鼠标中键、悬停菜单、弹窗按钮布局、搜索工具栏与自动聚焦、
// 隐藏设置/帮助按钮。布尔开关沿用既有 struct bind 解码路径。
func updateBehaviorOptions(c fiber.Ctx) error {
	var body struct {
		HideSettingsButton  bool `form:"hide-settings-button"`
		HideHelpButton      bool `form:"hide-help-button"`
		ShowSearchComponent bool `form:"show-search-component"`
		SearchAutoFocus     bool `form:"search-auto-focus"`
	}
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(http.StatusForbidden).JSON("提交数据缺失")
	}
	return saveMergedThenRender(c, func(options *model.Application) *fiber.Error {
		// 打开方式下拉（current/new）：模式存 Homepage，
		// 存量布尔同步为「非 current 即 true」——API/测试直接写布尔的路径不变。
		appMode := formvalue.Get(c, "app-open-mode")
		bookmarkMode := formvalue.Get(c, "bookmark-open-mode")
		options.OpenAppNewTab = appMode != "current"
		options.OpenBookmarkNewTab = bookmarkMode != "current"
		options.HideSettingsButton = body.HideSettingsButton
		options.HideHelpButton = body.HideHelpButton
		options.ShowSearchComponent = body.ShowSearchComponent
		options.DisabledSearchAutoFocus = !body.SearchAutoFocus
		homepage, err := homepageDraft()
		if err != nil {
			return fiber.NewError(http.StatusInternalServerError, "config error")
		}
		if ferr := applyNavigationFields(c, &homepage); ferr != nil {
			return ferr
		}
		return commitHomepage(homepage, options)
	}, func(c fiber.Ctx) error {
		define.SetDialogLayout(data.GetDialogLayout())
		return pageSettingsBehavior(c)
	})
}
