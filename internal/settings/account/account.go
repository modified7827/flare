// Package account 提供「账号」设置页：管理员信息、访问策略（免密开关、
// 站点可见性、会话时限）。访问策略持久化到 config.yml，启动门闸按
// 「环境变量显式 > config.yml > 内置默认」三层解析；保存后进程自重启生效。
package account

import (
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/modified7827/flare/config/data"
	"github.com/modified7827/flare/config/define"
	"github.com/modified7827/flare/config/model"
	"github.com/modified7827/flare/internal/auth"
	"github.com/modified7827/flare/internal/i18n"
	"github.com/modified7827/flare/internal/formvalue"
	"github.com/modified7827/flare/internal/pool"
	"github.com/modified7827/flare/internal/restart"
	"github.com/modified7827/flare/internal/security"
	version "github.com/modified7827/flare/third_party/versionkit"
)

// ExecSelf 为可测试注入的自重启入口（导出供其他包的测试替换）。
var ExecSelf = restart.Self

func RegisterRouting(e *fiber.App) {
	e.Get(define.SettingPages.Account.Path, auth.AuthRequired, pageAccount)
	e.Post(define.SettingPages.Account.Path, auth.AuthRequired, updateAccessOptions)
}

// privateContentCount 统计私有条目数（分类与条目），用于免密开启前的冲突校验。
func privateContentCount() (int, error) {
	count := 0
	for _, load := range []func() (model.Bookmarks, error){data.LoadFavoriteBookmarks, data.LoadNormalBookmarks} {
		doc, err := load()
		if err != nil {
			return 0, err
		}
		for _, c := range doc.Categories {
			if c.Private {
				count++
			}
		}
		for _, b := range doc.Items {
			if b.Private {
				count++
			}
		}
	}
	return count, nil
}

// envManaged 返回该输入是否由环境变量/CLI 显式接管（config.yml 中的对应项将被忽略）。
func envManaged(key string) bool {
	_, ok := define.AppFlags.RuntimeInputs[key]
	return ok
}

func pageAccount(c fiber.Ctx) error {
	return renderAccount(c, "")
}

func renderAccount(c fiber.Ctx, notice string) error {
	options, err := data.GetAllSettingsOptions()
	if err != nil {
		return c.Status(http.StatusInternalServerError).SendString("config error")
	}
	locale := options.Locale
	if locale == "" {
		locale = "zh"
	}
	isLogined := true
	if !define.AppFlags.DisableLoginMode {
		isLogined = auth.CheckUserIsLogin(c)
	}
	info, persistent := auth.SecurityStoreInfo(c)

	m := pool.GetTemplateMap()
	defer pool.PutTemplateMap(m)
	if auth.PersistentSecurity(c) {
		m["SecurityCSRFToken"] = auth.CSRFToken(c)
	}
	m["Locale"] = locale
	m["DebugMode"] = define.AppFlags.DebugMode
	m["DisableLoginMode"] = define.AppFlags.DisableLoginMode
	m["UserIsLogin"] = isLogined
	m["UserName"] = auth.GetUserName(c)
	m["LoginDate"] = auth.GetUserLoginDate(c)
	m["PageInlineStyle"] = define.GetPageInlineStyle()
	m["ThemeMode"] = define.GetThemeMode()
	m["PageAppearance"] = define.GetAppBodyStyle()
	m["SettingsURI"] = define.RegularPages.Settings.Path
	m["LoginURI"] = define.MiscPages.Login.Path
	m["LogoutURI"] = define.MiscPages.Logout.Path
	m["PageName"] = "Account"
	m["SettingsPageTitle"] = i18n.T(locale, "settings_page_account")
	m["SettingPages"] = define.SettingPages
	m["OptionTitle"] = options.Title
	m["OptionHideVersion"] = options.HideVersion
	if !options.HideVersion {
		m["Version"] = version.Version
		m["BuildDate"] = version.BuildDate
		m["COMMIT"] = version.Commit
	}
	m["OptionFooter"] = template.HTML(options.Footer)
	m["OptionEnableEncryptedLink"] = options.EnableEncryptedLink
	m["AccountNotice"] = notice

	// 账号信息（持久化安全状态）
	m["PersistentSecurity"] = persistent
	m["AccountUsername"] = info.Username
	m["AccountMode"] = info.Mode

	// 访问策略：生效值（当前 AppFlags）与来源；env 显式项在页面上锁定。
	m["DisableLogin"] = define.AppFlags.DisableLoginMode
	m["Visibility"] = define.AppFlags.Visibility
	m["DisableLoginManaged"] = envManaged("FLARE_DISABLE_LOGIN")
	m["VisibilityManaged"] = envManaged("FLARE_VISIBILITY")
	m["IdleManaged"] = envManaged("FLARE_SESSION_IDLE_MINUTES")
	m["AbsoluteManaged"] = envManaged("FLARE_SESSION_ABSOLUTE_HOURS")
	if options.SessionIdleMinutes > 0 {
		m["IdleMinutes"] = options.SessionIdleMinutes
	} else {
		m["IdleMinutes"] = int(security.IdleTimeout / time.Minute)
	}
	if options.SessionAbsoluteHours > 0 {
		m["AbsoluteHours"] = options.SessionAbsoluteHours
	} else {
		m["AbsoluteHours"] = int(security.AbsoluteTimeout / time.Hour)
	}
	// 开启登录需要的附加条件：trusted 模式需在保存时一并落地管理员凭据。
	m["NeedCredentials"] = !define.AppFlags.DisableLoginMode && info.Mode != security.ModeTrusted
	m["CanEnableLogin"] = info.Mode != "deployment"
	return c.Status(http.StatusOK).Render("settings.html", m)
}

func updateAccessOptions(c fiber.Ctx) error {
	var body struct {
		DisableLogin string `form:"disable-login"`
		Visibility   string `form:"visibility"`
		IdleMinutes  string `form:"idle-minutes"`
		AbsoluteHrs  string `form:"absolute-hours"`
		Username     string `form:"new-username"`
		Password     string `form:"new-password"`
		Password2    string `form:"new-password-confirm"`
	}
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(http.StatusForbidden).JSON("提交数据缺失")
	}
	info, _ := auth.SecurityStoreInfo(c)

	// 托管字段（env/CLI 显式接管）的输入在页面上是禁用态、不随表单提交——
	// 校验与交叉检查一律用生效值（define.AppFlags），且不写回 config.yml。
	disableLoginManaged := envManaged("FLARE_DISABLE_LOGIN")
	visibilityManaged := envManaged("FLARE_VISIBILITY")
	idleManaged := envManaged("FLARE_SESSION_IDLE_MINUTES")
	absoluteManaged := envManaged("FLARE_SESSION_ABSOLUTE_HOURS")

	disableLogin := strings.TrimSpace(body.DisableLogin) == "1"
	if disableLoginManaged {
		disableLogin = define.AppFlags.DisableLoginMode
	}
	visibility := strings.ToUpper(strings.TrimSpace(body.Visibility))
	if visibilityManaged {
		visibility = define.AppFlags.Visibility
	} else if visibility != "DEFAULT" && visibility != "PRIVATE" {
		return renderAccount(c, "站点可见性取值无效")
	}
	parseBound := func(raw string, min, max int64) (int, bool) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return 0, true
		}
		v, e := strconv.ParseInt(raw, 10, 64)
		if e != nil || v < min || v > max {
			return 0, false
		}
		return int(v), true
	}
	// 托管项用 -1 哨兵：UpdateAccessSettings 保持既有存储值不动。
	idle, absolute := -1, -1
	if !idleManaged {
		v, ok := parseBound(body.IdleMinutes, 1, 43200)
		if !ok {
			return renderAccount(c, "会话空闲时限需为 1–43200 分钟")
		}
		idle = v
	}
	if !absoluteManaged {
		v, ok := parseBound(body.AbsoluteHrs, 1, 8760)
		if !ok {
			return renderAccount(c, "会话绝对时限需为 1–8760 小时")
		}
		absolute = v
	}
	if disableLogin && visibility == "PRIVATE" {
		return renderAccount(c, "PRIVATE 可见性要求启用登录，不能同时开启免密模式")
	}
	if disableLogin {
		if count, err := privateContentCount(); err != nil {
			return renderAccount(c, "无法读取内容以校验私有条目")
		} else if count > 0 {
			return renderAccount(c, "存在私有条目，开启免密模式会导致启动安全检查拒绝服务；请先清除私有标记")
		}
	}
	if !disableLogin && !envManaged("FLARE_DISABLE_LOGIN") {
		switch info.Mode {
		case "deployment":
			return renderAccount(c, "凭据由部署配置（FLARE_PASS）管理，请通过环境变量开启登录")
		case security.ModeTrusted, "":
			// 免密实例开启登录：需同时创建本地管理员凭据。
			username := strings.TrimSpace(body.Username)
			if username == "" || body.Password == "" {
				return renderAccount(c, "开启登录需要同时设置管理员用户名与密码")
			}
			if body.Password != body.Password2 {
				return renderAccount(c, "两次输入的密码不一致")
			}
			if err := auth.SetLocalCredentials(c, username, body.Password); err != nil {
				return renderAccount(c, "凭据落地失败："+err.Error())
			}
		}
	}

	// env 显式项不写入 config.yml（保留未设置，继续由 env/默认接管）。
	var disableLoginPtr *bool
	if !envManaged("FLARE_DISABLE_LOGIN") {
		disableLoginPtr = &disableLogin
	}
	visibilityValue := ""
	if !envManaged("FLARE_VISIBILITY") {
		visibilityValue = visibility
	}
	// 加密链接开关：checkbox+hidden 成对，携带时必为 "0"/"1"；
	// 经全量合并写入，其余字段原样保留。
	if c.Request().PostArgs().Has("enable-encrypted-link") {
		encValue := formvalue.Last(c, "enable-encrypted-link")
		if encValue != "0" && encValue != "1" {
			return renderAccount(c, "加密链接开关取值无效")
		}
		if options, err := data.GetAllSettingsOptions(); err == nil {
			options.EnableEncryptedLink = encValue == "1"
			if !data.ReplaceSettings(options) {
				return renderAccount(c, "保存配置失败")
			}
		}
	}
	if !data.UpdateAccessSettings(disableLoginPtr, visibilityValue, idle, absolute) {
		return renderAccount(c, "保存配置失败")
	}
	return restartNotice(c)
}

// restartNotice 提示保存成功并延迟自重启，使新配置经启动门闸重新解析生效。
func restartNotice(c fiber.Ctx) error {
	go func() {
		time.Sleep(800 * time.Millisecond)
		_ = ExecSelf()
	}()
	c.Set("Cache-Control", "private, no-store")
	return c.Type("html", "utf-8").SendString(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Flare 正在重启</title>
<style>body{font-family:system-ui,-apple-system,"Segoe UI",sans-serif;max-width:30rem;margin:12vh auto;padding:0 1rem;color:#1c1c1e}
main{background:#fff;border:1px solid #e3e3e6;border-radius:14px;padding:1.6rem 2rem}
h1{font-size:1.35rem;margin:.2rem 0 1rem}p{line-height:1.6}</style></head><body><main><h1>已保存，正在重启</h1>
<p>访问策略已写入配置，程序正在自动重启（约 1–3 秒），随后将跳转到设置页。</p>
<p><a href="` + define.SettingPages.Account.Path + `">若未自动跳转，请点击这里</a></p>
<script>setTimeout(function(){location.href="` + define.SettingPages.Account.Path + `"},2500)</script></main></body></html>`)
}

