package favicon

import (
	"crypto/tls"
	"errors"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const (
	maxHTMLBytes  = 512 << 10 // 页面最多读 512KB
	maxImageBytes = 256 << 10 // 图标最多读 256KB，超出视为失败
	maxRedirects  = 3
)

var errNonImage = errors.New("favicon: response is not a supported image")

// fetchClient 只跟随 http/https 跳转且最多 3 跳；TLS 放行自签证书，
// 因为内网 NAS/自管服务是本项目的典型部署场景，其 HTTPS 证书通常不可公开验证。
var fetchClient = &http.Client{
	Timeout: 5 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects {
			return errors.New("favicon: too many redirects")
		}
		scheme := strings.ToLower(req.URL.Scheme)
		if scheme != "http" && scheme != "https" {
			return errors.New("favicon: non-http redirect")
		}
		return nil
	},
	Transport: &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // 见上方注释：内网自签证书场景
	},
}

// fetchOrigin 抓取 origin 的图标：先解析首页 <link> 候选，失败后回退 /favicon.ico。
// 成功返回图标字节、Content-Type 与文件扩展名。
func fetchOrigin(origin string) ([]byte, string, string, error) {
	var lastErr error
	for _, candidate := range originCandidates(origin) {
		body, contentType, ext, err := fetchImage(candidate)
		if err == nil {
			return body, contentType, ext, nil
		}
		lastErr = err
	}
	body, contentType, ext, err := fetchImage(origin + "/favicon.ico")
	if err != nil {
		if lastErr != nil {
			return nil, "", "", lastErr
		}
		return nil, "", "", err
	}
	return body, contentType, ext, nil
}

// originCandidates 按优先级列出页面声明的图标地址：
// apple-touch-icon（含 -precomposed）> 带 sizes 的 icon（尺寸大者先）> 其他 rel 含 icon 的链接。
func originCandidates(origin string) []string {
	page, err := http.NewRequest(http.MethodGet, origin+"/", nil)
	if err != nil {
		return nil
	}
	page.Header.Set("User-Agent", "Flare-Favicon/1.0")
	response, err := fetchClient.Do(page)
	if err != nil {
		return nil
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil
	}
	base := response.Request.URL // 重定向后的最终页面地址，用于解析相对路径
	type candidate struct {
		url      string
		priority int
		size     int
	}
	var candidates []candidate
	doc, err := html.Parse(io.LimitReader(response.Body, maxHTMLBytes))
	if err != nil {
		return nil
	}
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "link" {
			var rel, href, sizes string
			for _, attr := range node.Attr {
				switch strings.ToLower(attr.Key) {
				case "rel":
					rel = strings.ToLower(attr.Val)
				case "href":
					href = attr.Val
				case "sizes":
					sizes = attr.Val
				}
			}
			if href == "" || !strings.Contains(rel, "icon") {
				return
			}
			resolved, err := base.Parse(href)
			if err != nil {
				return
			}
			switch {
			case strings.Contains(rel, "apple-touch-icon"):
				candidates = append(candidates, candidate{resolved.String(), 0, 0})
			case sizes != "" && sizes != "any":
				candidates = append(candidates, candidate{resolved.String(), 1, iconSize(sizes)})
			default:
				candidates = append(candidates, candidate{resolved.String(), 2, iconSize(sizes)})
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(doc)
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].priority != candidates[j].priority {
			return candidates[i].priority < candidates[j].priority
		}
		return candidates[i].size > candidates[j].size
	})
	urls := make([]string, 0, len(candidates))
	for _, c := range candidates {
		urls = append(urls, c.url)
	}
	return urls
}

// iconSize 取 sizes 属性里最大的边长乘积；"any" 或不可解析按 0 处理。
func iconSize(sizes string) int {
	best := 0
	for _, token := range strings.Fields(sizes) {
		parts := strings.SplitN(strings.ToLower(token), "x", 2)
		if len(parts) != 2 {
			continue
		}
		w, err1 := strconv.Atoi(parts[0])
		h, err2 := strconv.Atoi(parts[1])
		if err1 == nil && err2 == nil && w*h > best {
			best = w * h
		}
	}
	return best
}

// fetchImage 下载并校验图标内容：最多 256KB，类型必须是支持的图片。
func fetchImage(rawURL string) ([]byte, string, string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, "", "", err
	}
	if scheme := strings.ToLower(u.Scheme); scheme != "http" && scheme != "https" {
		return nil, "", "", errors.New("favicon: icon URL is not http/https")
	}
	request, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", "", err
	}
	request.Header.Set("User-Agent", "Flare-Favicon/1.0")
	response, err := fetchClient.Do(request)
	if err != nil {
		return nil, "", "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, "", "", errors.New("favicon: icon request failed: " + response.Status)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxImageBytes+1))
	if err != nil {
		return nil, "", "", err
	}
	if len(body) > maxImageBytes {
		return nil, "", "", errors.New("favicon: icon exceeds 256KB limit")
	}
	contentType, ext, ok := sniffImage(body)
	if !ok {
		return nil, "", "", errNonImage
	}
	return body, contentType, ext, nil
}

// sniffImage 识别图片类型；SVG 无可靠 magic bytes，按文本前缀判断。
func sniffImage(body []byte) (contentType, ext string, ok bool) {
	if len(body) == 0 {
		return "", "", false
	}
	switch http.DetectContentType(body) {
	case "image/png":
		return "image/png", ".png", true
	case "image/jpeg":
		return "image/jpeg", ".jpg", true
	case "image/gif":
		return "image/gif", ".gif", true
	case "image/webp":
		return "image/webp", ".webp", true
	case "image/x-icon", "image/vnd.microsoft.icon":
		return "image/vnd.microsoft.icon", ".ico", true
	}
	head := strings.TrimSpace(string(body[:min(len(body), 512)]))
	if strings.HasPrefix(head, "<svg") || (strings.HasPrefix(head, "<?xml") && strings.Contains(head, "<svg")) {
		return "image/svg+xml", ".svg", true
	}
	return "", "", false
}
