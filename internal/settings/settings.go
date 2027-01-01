package settings

import (
	"net/http"

	"github.com/gofiber/fiber/v3"

	"github.com/modified7827/flare/config/define"
)

func RegisterRouting(e *fiber.App) {
	e.Get(define.RegularPages.Settings.Path, pageHome)
	e.Get(define.RegularPages.Settings.Path+"/", pageHome)
}

// pageHome 设置中心已拆分为独立页并从功能菜单进入；/settings 不再承载入口。
func pageHome(c fiber.Ctx) error {
	return c.Redirect().Status(http.StatusFound).To(define.RegularPages.Features.Path)
}
