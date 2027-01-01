package home

import (
	"github.com/gofiber/fiber/v3"
	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/model"
	"github.com/modified7827/flare/internal/auth"
)

type requestSettingsKey struct{}
type settingsSnapshot struct {
	value model.Application
	err   error
}

// The snapshot is read-only and lives only for this request. Cache errors too:
// a later helper must not repair a failed tentative read or mix configurations.
func requestSettings(c fiber.Ctx) (model.Application, error) {
	if snapshot, ok := c.Locals(requestSettingsKey{}).(settingsSnapshot); ok {
		return snapshot.value, snapshot.err
	}
	var snapshot settingsSnapshot
	if auth.BufferedReadTentative(c) {
		snapshot.value, snapshot.err = data.ReadExistingSettingsOptions()
	} else {
		snapshot.value, snapshot.err = data.GetAllSettingsOptions()
	}
	resolveRequestOpenModes(&snapshot.value)
	c.Locals(requestSettingsKey{}, snapshot)
	return snapshot.value, snapshot.err
}

// resolveRequestOpenModes 把 Homepage 打开方式解析为渲染用有效布尔：
// 显式 mode（current/new）优先，空值沿用存量布尔——老配置与直接写
// 布尔的 API/测试行为不变；历史值 background 由 ResolveOpenMode 按 new
// 读取。鼠标中键行为与正键打开方式相互独立。
func resolveRequestOpenModes(options *model.Application) {
	var hp model.HomepageOptions
	if options.Homepage != nil {
		hp = *options.Homepage
	}
	options.OpenAppNewTab = model.ResolveOpenMode(hp.AppOpenMode, options.OpenAppNewTab) != "current"
	options.OpenBookmarkNewTab = model.ResolveOpenMode(hp.BookmarkOpenMode, options.OpenBookmarkNewTab) != "current"
}
func requestReadableCategory(c fiber.Ctx, id string, administrator bool) bool {
	if auth.BufferedReadTentative(c) {
		visible, err := data.ReadableExistingBookmarkCategory(id, administrator)
		return err == nil && visible
	}
	return readableCategory(id, administrator)
}
