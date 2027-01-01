package appearance

import (
	"net/http"

	"github.com/gofiber/fiber/v3"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/define"
	"github.com/modified7827/flare/config/model"
	"github.com/modified7827/flare/internal/formvalue"
	"github.com/modified7827/flare/internal/i18n"
)

// updateAppearanceOptions 保存「外观」页字段：界面语言、明暗模式、强调色、
// 导航文字大小、首页标题大小。主题模式与强调色为即时提交型小表单
// （仅携带被点击按钮的字段），按字段 presence 分流；其余设置页的字段
// 一律不感知、不覆盖。
func updateAppearanceOptions(c fiber.Ctx) error {
	// 明暗模式即时提交：仅携带 theme_mode。
	if mode := formvalue.Get(c, "theme_mode"); mode != "" {
		return saveMergedThenRender(c, func(options *model.Application) *fiber.Error {
			options.ThemeMode = mode
			return nil
		}, func(c fiber.Ctx) error {
			define.SetThemeMode(data.GetThemeMode())
			return pageAppearance(c)
		})
	}
	// 强调色即时提交：预设按钮（accent，含 default 恢复）或自定义取色（accent_apply+accent_custom）。
	if formvalue.Get(c, "accent") != "" || formvalue.Get(c, "accent_apply") != "" {
		raw := formvalue.Get(c, "accent")
		if formvalue.Get(c, "accent_apply") != "" {
			raw = formvalue.Get(c, "accent_custom")
		}
		color := define.NormalizeAccentColor(raw)
		if color == "" && raw != "" && raw != "default" {
			return c.Status(http.StatusBadRequest).SendString("Invalid accent color")
		}
		if raw == "default" {
			color = ""
		}
		return saveMergedThenRender(c, func(options *model.Application) *fiber.Error {
			options.AccentColor = color
			return nil
		}, func(c fiber.Ctx) error {
			define.SetAccentColor(color)
			return pageAppearance(c)
		})
	}
	// 主表单：界面语言 + 文字/标题大小。
	if locale := formvalue.Get(c, "locale"); locale != "" {
		if _, ok := i18n.ParseLocale(locale); !ok {
			return c.Status(http.StatusBadRequest).SendString(i18n.T(settingsLocale(), "settings_invalid_locale"))
		}
	}
	return saveMergedThenRender(c, func(options *model.Application) *fiber.Error {
		if locale := formvalue.Get(c, "locale"); locale != "" {
			normalized, ok := i18n.ParseLocale(locale)
			if !ok {
				return fiber.NewError(http.StatusBadRequest, "invalid locale")
			}
			options.Locale = normalized
		}
		homepage, err := homepageDraft()
		if err != nil {
			return fiber.NewError(http.StatusInternalServerError, "config error")
		}
		if ferr := applyTypographyFields(c, &homepage); ferr != nil {
			return ferr
		}
		return commitHomepage(homepage, options)
	}, pageAppearance)
}
