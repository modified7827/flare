// Package linkcheck 提供导航条目的可达性检查（死链扫描）。
// 检查语义：HEAD 优先，被拒/异常时回退 GET（只取响应头后关闭），
// 跟随重定向，超时即判死链。非 http(s) 条目不检查（标记跳过）。
package linkcheck

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// CheckTimeout 是单条 URL 的完整检查时限。
	CheckTimeout = 8 * time.Second
	// 判定阈值：最终状态码 < 400 视为可达。
	statusDeadFloor = 400
)

var client = &http.Client{
	Timeout: CheckTimeout,
	Transport: &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		DialContext:         (&net.Dialer{Timeout: 6 * time.Second}).DialContext,
		TLSHandshakeTimeout: 6 * time.Second,
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
		MaxIdleConns:        64,
		IdleConnTimeout:     30 * time.Second,
	},
}

// Checkable 判定 URL 是否值得走 HTTP 检查。
// 模板占位（{origin} 等）、非 http(s) 协议一律跳过。
func Checkable(rawurl string) bool {
	if rawurl == "" || strings.Contains(rawurl, "{") {
		return false
	}
	u, err := url.Parse(rawurl)
	if err != nil {
		return false
	}
	return u.Scheme == "http" || u.Scheme == "https"
}

// 内网域名后缀：单标签主机名（nas、router）与常见局域网 TLD。
var intranetTLDs = map[string]bool{
	"local": true, "lan": true, "internal": true, "home": true,
	"corp": true, "intranet": true, "test": true, "localhost": true,
}

// IsIntranet 判定 URL 指向内网目标：私有/回环/链路本地/CGNAT 地址，
// 或单标签主机名与内网域名后缀。
// 用途：容器/跨网段部署时服务端探测不可达的内网地址不算死链，
// 单列出来交给浏览器侧复核。
func IsIntranet(rawurl string) bool {
	u, err := url.Parse(rawurl)
	if err != nil {
		return false
	}
	host := u.Hostname()
	if host == "" {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
			ip.IsLinkLocalMulticast() || ip.IsUnspecified() || inCGNAT(ip)
	}
	if !strings.Contains(host, ".") {
		return true
	}
	tld := host[strings.LastIndex(host, ".")+1:]
	return intranetTLDs[strings.ToLower(tld)]
}

// inCGNAT 覆盖运营商级 NAT 段 100.64.0.0/10（Go 的 IsPrivate 不含此段）。
func inCGNAT(ip net.IP) bool {
	v4 := ip.To4()
	if v4 == nil {
		return false
	}
	return v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127
}

// Check 检查单条 URL，返回最终状态码与错误（可达时 err 为 nil）。
// HEAD 得到 4xx/5xx 时回退 GET——部分站点（WAF/CDN）对 HEAD 不友好。
func Check(ctx context.Context, rawurl string) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, CheckTimeout)
	defer cancel()
	code, err := probe(ctx, http.MethodHead, rawurl)
	if err == nil && code < statusDeadFloor {
		return code, nil
	}
	// HEAD 被拒或异常时回退 GET 复核——部分站点（WAF/CDN）只挡 HEAD。
	code, err = probe(ctx, http.MethodGet, rawurl)
	if err != nil {
		return 0, err
	}
	return code, nil
}

// Dead 按检查输出判定死链：网络错误，或最终状态码 >= 400。
func Dead(code int, err error) bool {
	return err != nil || code >= statusDeadFloor
}

func probe(ctx context.Context, method, rawurl string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, method, rawurl, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", "flare-linkcheck/1.0")
	req.Header.Set("Accept", "*/*")
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if method == http.MethodGet {
		// 只确认可达性：读少量字节即关闭，避免大响应拖累扫描。
		_, _ = io.CopyN(io.Discard, resp.Body, 1024)
	} else {
		_, _ = io.Copy(io.Discard, resp.Body)
	}
	return resp.StatusCode, nil
}

// Describe 把检查输出翻译成用户可读的状态说明。
func Describe(code int, errText string) string {
	if errText != "" {
		return "连接失败: " + errText
	}
	return fmt.Sprintf("HTTP %d", code)
}
