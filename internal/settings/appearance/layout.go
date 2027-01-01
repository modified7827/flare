package appearance

import (
	"net/http"

	"github.com/gofiber/fiber/v3"

	"github.com/modified7827/flare/config/model"
)

// updateLayoutOptions 保存「书签布局」页字段：书签布局、分类导航与默认
// 分类、排序、桌面列数、移动端布局、隐藏应用描述。全部经 presence 门控
// 的 Homepage 合并逻辑，未携带字段不动存量。
func updateLayoutOptions(c fiber.Ctx) error {
	return saveMergedThenRender(c, func(options *model.Application) *fiber.Error {
		homepage, err := homepageDraft()
		if err != nil {
			return fiber.NewError(http.StatusInternalServerError, "config error")
		}
		if ferr := applyTypographyFields(c, &homepage); ferr != nil {
			return ferr
		}
		if ferr := applyNavigationFields(c, &homepage); ferr != nil {
			return ferr
		}
		return commitHomepage(homepage, options)
	}, pageSettingsLayout)
}
