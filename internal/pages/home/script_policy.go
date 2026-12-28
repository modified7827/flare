package home

import (
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/modified7827/flare/config/define"
	"github.com/modified7827/flare/internal/clock"
	"github.com/modified7827/flare/internal/navui"
	"github.com/modified7827/flare/internal/searchui"
)

// applyHomeScriptPolicy 装配主页脚本的 CSP 哈希白名单。
// 搜索引擎功能移除后仅剩时钟增强、快捷键与本地输入即搜三个受信脚本。
func applyHomeScriptPolicy(c fiber.Ctx, withClock, withSearch, withNavAdmin, withNavTrack bool) {
	if define.AppFlags.DisableCSP {
		return
	}
	var hashes []string
	if withSearch {
		hashes = append(hashes, searchui.ShortcutsHash(), searchui.FilterHash())
	}
	if withNavAdmin {
		hashes = append(hashes, navui.Hash())
	}
	if withNavTrack {
		hashes = append(hashes, navui.TrackHash())
	}
	if withClock {
		hashes = append(hashes, strings.TrimPrefix(strings.SplitN(clock.Policy(), ";", 2)[0], "script-src "))
	}
	if len(hashes) == 0 {
		return
	}
	policy := "script-src " + strings.Join(hashes, " ") + "; script-src-attr 'none';"
	c.Set("Content-Security-Policy", policy+" object-src 'none'; base-uri 'none'; require-trusted-types-for 'script';")
}
