package server

import (
	"html"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/modified7827/flare/config/define"
	"github.com/modified7827/flare/internal/formvalue"
	"github.com/modified7827/flare/internal/restart"
)

// execSelf 为可测试注入的自重启入口；setup 成功后经延迟调用，
// 使新进程重新走 PrepareSecurity 进入就绪态。
var execSelf = restart.Self

// registerSetupRoutes 在 StartupStatus=="new" 的引导应用上挂载首启初始化
// 向导：创建管理员账号 → 进程自重启 → 登录。
func registerSetupRoutes(e *fiber.App) {
	e.Use(func(c fiber.Ctx) error {
		if c.Path() != "/setup" {
			return c.Redirect().To("/setup")
		}
		return c.Next()
	})
	e.Get("/setup", func(c fiber.Ctx) error {
		return renderSetupForm(c, "", formvalue.Get(c, "username"))
	})
	e.Post("/setup", handleSetupSubmit)
}

func handleSetupSubmit(c fiber.Ctx) error {
	username := strings.TrimSpace(formvalue.Get(c, "username"))
	password := formvalue.Get(c, "password")
	confirm := formvalue.Get(c, "confirm_password")
	complete := define.AppFlags.CompleteSetup
	if complete == nil {
		return renderSetupForm(c, "初始化暂不可用，请查看终端日志。", username)
	}
	if username == "" {
		return renderSetupForm(c, "用户名不能为空。", username)
	}
	if password != confirm {
		return renderSetupForm(c, "两次输入的密码不一致。", username)
	}
	if err := complete(username, password); err != nil {
		return renderSetupForm(c, "初始化失败："+err.Error(), username)
	}
	// 响应先写出，再延迟自重启；新进程重新走 PrepareSecurity 后进入就绪态。
	go func() {
		time.Sleep(800 * time.Millisecond)
		_ = execSelf()
	}()
	c.Set("Cache-Control", "private, no-store")
	return c.Type("html", "utf-8").SendString(setupPage(`<h1>初始化完成</h1>
<p>管理员账号已创建，程序正在自动重启（约 1–3 秒），随后将跳转到登录页。</p>
<p><a href="/login">若未自动跳转，请点击这里登录</a></p>
<script>setTimeout(function(){location.href="/login"},2500)</script>`))
}

func renderSetupForm(c fiber.Ctx, message, username string) error {
	c.Set("Cache-Control", "private, no-store")
	var notice string
	if message != "" {
		notice = `<p class="setup-error">` + html.EscapeString(message) + `</p>`
	}
	return c.Type("html", "utf-8").SendString(setupPage(`<h1>创建管理员账号</h1>
<p>当前实例已启用登录（PRIVATE），尚未配置管理员。请创建访问账号与密码，创建成功后程序将自动重启并进入登录。</p>
` + notice + `
<form method="post" action="/setup">
<label>用户名 <input name="username" autocomplete="username" required maxlength="256" value="` + html.EscapeString(username) + `"></label>
<label>密码 <input type="password" name="password" autocomplete="new-password" required minlength="15" maxlength="128"></label>
<label>确认密码 <input type="password" name="confirm_password" autocomplete="new-password" required minlength="15" maxlength="128"></label>
<p class="setup-hint">密码要求 15–128 个字符，且不能是常见弱密码。</p>
<button type="submit">创建并登录</button>
</form>`))
}

// setupPage 输出与引导页一致的极简页面骨架（引导态不加载主题资源）。
func setupPage(body string) string {
	return `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Flare 初始化</title>
<style>body{font-family:system-ui,-apple-system,"Segoe UI",sans-serif;max-width:30rem;margin:12vh auto;padding:0 1rem;color:#1c1c1e}
main{background:#fff;border:1px solid #e3e3e6;border-radius:14px;padding:1.6rem 2rem}
h1{font-size:1.35rem;margin:.2rem 0 1rem}p{line-height:1.6}
label{display:block;margin:.9rem 0 .2rem;font-weight:500}
input{width:100%;box-sizing:border-box;margin-top:.3rem;padding:.55rem .7rem;border:1px solid #d1d1d6;border-radius:8px;font-size:1rem}
button{margin-top:1.2rem;width:100%;padding:.65rem;font-size:1rem;border:0;border-radius:8px;background:#0a84ff;color:#fff;cursor:pointer}
.setup-error{background:#ffe9e8;border:1px solid #ffb3ad;color:#b3261e;border-radius:8px;padding:.5rem .8rem}
.setup-hint{color:#6e6e73;font-size:.85rem}</style></head><body><main>` + body + `</main></body></html>`
}
