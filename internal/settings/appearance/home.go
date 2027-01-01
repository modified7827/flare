package appearance

import (
	"net/http"

	"github.com/gofiber/fiber/v3"

	"github.com/modified7827/flare/config/model"
)

// updateHomeOptions 保存「首页内容」页字段：站点标题/页头/页脚、标题组件
// 与问候语、日期时间与全部时钟设置、应用/书签开关、统计卡片与区间、
// 隐藏版本号。布尔开关的解析沿用既有 struct bind（与原界面页同一解码
// 路径，checkbox+hidden 成对提交语义不变）。
func updateHomeOptions(c fiber.Ctx) error {
	var body struct {
		Title         string `form:"title"`
		Header        string `form:"header"`
		Footer        string `form:"footer"`
		Greetings     string `form:"greetings"`
		ShowTitle     bool   `form:"show-title"`
		ShowDateTime  bool   `form:"show-datetime"`
		ShowApps      bool   `form:"show-apps"`
		ShowBookmarks bool   `form:"show-bookmarks"`
		HideVersion   bool   `form:"hide-version"`
	}
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(http.StatusForbidden).JSON("提交数据缺失")
	}
	return saveMergedThenRender(c, func(options *model.Application) *fiber.Error {
		options.Title = body.Title
		options.Header = body.Header
		options.Footer = body.Footer
		options.Greetings = body.Greetings
		options.ShowTitle = body.ShowTitle
		options.ShowDateTime = body.ShowDateTime
		options.ShowApps = body.ShowApps
		options.ShowBookmarks = body.ShowBookmarks
		options.HideVersion = body.HideVersion
		if ferr := applyClockFields(c, options); ferr != nil {
			return ferr
		}
		homepage, err := homepageDraft()
		if err != nil {
			return fiber.NewError(http.StatusInternalServerError, "config error")
		}
		if ferr := applyNavigationFields(c, &homepage); ferr != nil {
			return ferr
		}
		return commitHomepage(homepage, options)
	}, pageSettingsHome)
}
