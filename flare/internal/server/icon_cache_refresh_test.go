package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/soulteary/flare/config/define"
	"github.com/soulteary/flare/config/model"
	"github.com/stretchr/testify/require"
)

// 免登录模式下 POST 立即刷新端点：离线拒绝并提示。
// 离线拒绝发生在启动扫描与记录冷却之前，因此本用例不污染 defaultService
// 的任何手动触发状态，与其它用例无顺序耦合。
func TestIconCacheRefreshEndpointOffline(t *testing.T) {
	original := define.AppFlags
	defer func() { define.AppFlags = original }()
	t.Chdir(t.TempDir())
	t.Setenv("FLARE_BASELINE", "1")
	handler, err := NewRouter(&model.Flags{Port: 5005, DisableLoginMode: true, EnableOfflineMode: true})
	require.NoError(t, err)
	for _, scope := range []string{"", "?scope=all", "?scope=missing", "?scope=bogus"} {
		req := httptest.NewRequest(http.MethodPost, "/settings/appearance/icon-cache/refresh"+scope, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusSeeOther, rec.Code, "scope %q", scope)
		require.Equal(t, "/settings/appearance?icon-cache=offline", rec.Header().Get("Location"), "scope %q", scope)
	}
}

// 冷却行为端到端验证。进程内 defaultService 的冷却时间戳跨测试共享，
// 因此全部正向触发集中在这一处并依赖严格顺序（missing 先行，全包唯一）。
// 两个按钮共享同一冷却：任一 scope 触发后，两个 scope 都进入冷却。
// 测试运行目录为临时空目录，书签为空，触发的后台扫描无链接可抓、即刻结束；
// started 断言用 Eventually 吸收扫描单飞窗口的调度抖动，cooldown 断言则天然
// 确定——requestManual 先查冷却再抢单飞，冷却中的拒绝与扫描状态无关。
// 注意：scope 路由（missing→scanMissingOnly、缺省/其他→scanAll）在共享冷却下
// 不再有 HTTP 层可观测差异，其语义由 internal/favicon 包单元测试覆盖。
func TestIconCacheRefreshScopeAndCooldown(t *testing.T) {
	original := define.AppFlags
	defer func() { define.AppFlags = original }()
	t.Chdir(t.TempDir())
	t.Setenv("FLARE_BASELINE", "1")
	handler, err := NewRouter(&model.Flags{Port: 5005, DisableLoginMode: true})
	require.NoError(t, err)
	post := func(target string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, target, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusSeeOther, rec.Code)
		return rec
	}
	startedLocation := "/settings/appearance?icon-cache=started"
	endpoint := "/settings/appearance/icon-cache/refresh"

	// missing 首次触发成功。
	require.Eventually(t, func() bool {
		return post(endpoint+"?scope=missing").Header().Get("Location") == startedLocation
	}, 2*time.Second, 5*time.Millisecond)
	// 冷却中再次触发：重定向带 cooldown 与 wait 分钟数（刚触发，向上取整为 30）。
	rec := post(endpoint + "?scope=missing")
	require.Equal(t, "/settings/appearance?icon-cache=cooldown&wait=30", rec.Header().Get("Location"))

	// 共享冷却：missing 触发后，缺省 scope（all）与显式 scope=all 同样被拒绝——
	// 两个按钮互斥，任一使用后另一个半小时内不可再用。
	for _, target := range []string{endpoint, endpoint + "?scope=all"} {
		rec = post(target)
		location := rec.Header().Get("Location")
		require.True(t, strings.HasPrefix(location, "/settings/appearance?icon-cache=cooldown&wait="), location)
	}

	// 冷却中的设置在页面上禁用两个按钮并提示剩余分钟。
	// 内联样式表本身含 :disabled 文本，必须按 formaction 之后的片段断言。
	req := httptest.NewRequest(http.MethodGet, "/settings/appearance", nil)
	page := httptest.NewRecorder()
	handler.ServeHTTP(page, req)
	require.Equal(t, http.StatusOK, page.Code)
	body := page.Body.String()
	for _, scope := range []string{"all", "missing"} {
		idx := strings.Index(body, `refresh?scope=`+scope+`"`)
		require.NotEqual(t, -1, idx, scope)
		seg := body[idx:]
		if len(seg) > 120 {
			seg = seg[:120]
		}
		require.Contains(t, seg, "disabled", scope)
	}
	require.Contains(t, body, "分钟后可再次使用")
}

// 重定向回外观设置页后，页面按查询参数展示对应提示条。
func TestIconCacheRefreshNoticeOnAppearancePage(t *testing.T) {
	original := define.AppFlags
	defer func() { define.AppFlags = original }()
	t.Chdir(t.TempDir())
	t.Setenv("FLARE_BASELINE", "1")
	handler, err := NewRouter(&model.Flags{Port: 5005, DisableLoginMode: true, EnableOfflineMode: true})
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodGet, "/settings/appearance?icon-cache=offline", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	require.Contains(t, body, "settings-notice")
	require.Contains(t, body, "离线模式下不抓取图标")
	// 两个按钮分别带 scope 覆盖提交目标，统计文本带缓存数字。
	require.Contains(t, body, `formaction="/settings/appearance/icon-cache/refresh?scope=all"`)
	require.Contains(t, body, `formaction="/settings/appearance/icon-cache/refresh?scope=missing"`)
	require.Contains(t, body, "重新抓取全部图标")
	require.Contains(t, body, "立即获取缺失图标")
	require.Contains(t, body, "已缓存 0 个站点")
	// 冷却提示条带分钟数插值。
	req = httptest.NewRequest(http.MethodGet, "/settings/appearance?icon-cache=cooldown&wait=23", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), "手动刷新冷却中，请 23 分钟后再试")
}
