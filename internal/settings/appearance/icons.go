package appearance

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/modified7827/flare/config/define"
	"github.com/modified7827/flare/config/model"
	"github.com/modified7827/flare/internal/auth"
	"github.com/modified7827/flare/internal/favicon"
	"github.com/modified7827/flare/internal/formvalue"
)

// updateIconOptions 保存「图标」页字段：图标模式、自动刷新天数、失败重试间隔。
func updateIconOptions(c fiber.Ctx) error {
	var body struct {
		IconRefreshDays int `form:"icon-refresh-days"`
		IconRetryHours  int `form:"icon-retry-hours"`
	}
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(http.StatusForbidden).JSON("提交数据缺失")
	}
	return saveMergedThenRender(c, func(options *model.Application) *fiber.Error {
		if formvalue.Get(c, "icon-mode") == "FILLING" {
			options.IconMode = "FILLING"
		} else {
			options.IconMode = "DEFAULT"
		}
		options.IconRefreshDays = favicon.DefaultIconRefreshDays
		if body.IconRefreshDays >= 1 && body.IconRefreshDays <= favicon.MaxIconRefreshDays {
			options.IconRefreshDays = body.IconRefreshDays
		}
		options.IconRetryHours = favicon.DefaultIconRetryHours
		if body.IconRetryHours >= 1 && body.IconRetryHours <= favicon.MaxIconRetryHours {
			options.IconRetryHours = body.IconRetryHours
		}
		return nil
	}, pageSettingsIcons)
}

// refreshIconCache 触发一轮手动图标扫描并重定向回图标设置页。
// scope=all 重新抓取全部图标，scope=missing 只抓缺失图标；
// 缺省或非法 scope 一律按 all 处理，防止误用导致语义不明。
// 安全检查与设置 POST 一致：持久安全模式下先 Revalidate，再用
// AuthorizedWrite 串行化触发决定。这里虽不写配置，但会触发网络抓取与
// 磁盘写（图标文件与索引），需要同等保护；fn 内只翻转内存单飞标志并
// 启动后台 goroutine，不做渲染或安全操作，符合 AuthorizedWrite 对
// 回调"仅修改数据"的约束。
func refreshIconCache(c fiber.Ctx) error {
	if auth.PersistentSecurity(c) && !auth.Revalidate(c) {
		return c.Status(http.StatusUnauthorized).SendString("AUTH_REQUIRED")
	}
	all := c.Query("scope") != "missing"
	started := false
	offline := define.AppFlags.EnableOfflineMode
	if err := auth.AuthorizedWrite(c, func() error {
		if all {
			started, _ = favicon.RequestRefreshAll()
		} else {
			started, _ = favicon.RequestFetchMissing()
		}
		return nil
	}); err != nil {
		return err
	}
	result := "started"
	wait := 0
	switch {
	case started:
	case offline:
		result = "offline"
	default:
		// 冷却检查先于单飞检查：started=false 时若该按钮冷却剩余为正，
		// 拒绝原因必为冷却；剩余为 0 则必是另一扫描进行中。
		allRemaining, missingRemaining := favicon.ManualCooldowns()
		remaining := allRemaining
		if !all {
			remaining = missingRemaining
		}
		if remaining > 0 {
			result = "cooldown"
			wait = int((remaining + time.Minute - 1) / time.Minute)
		} else {
			result = "running"
		}
	}
	target := define.SettingPages.SettingsIcons.Path + "?icon-cache=" + result
	if wait > 0 {
		target += "&wait=" + strconv.Itoa(wait)
	}
	return c.Redirect().Status(http.StatusSeeOther).To(target)
}
