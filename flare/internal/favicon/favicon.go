// Package favicon 服务端抓取并本地缓存网站图标，替代公共 favicon 服务。
//
// 安全说明：抓取地址只来自已保存的非私有书签，匿名访问者无法注入地址；
// 私有书签永远不抓；抓到的内容只作为图片提供（nosniff + sandbox CSP），
// 不作为脚本或页面执行。
package favicon

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// 图标记录：每个站点 origin 一条，元数据集中在 index.json。
type record struct {
	Origin      string    `json:"origin"`
	File        string    `json:"file"`
	ContentType string    `json:"contentType"`
	FetchedAt   time.Time `json:"fetchedAt"`
	LastAttempt time.Time `json:"lastAttempt"`
	Failed      bool      `json:"failed"`
}

// service 持有图标存储的全部状态；生产环境使用 defaultService，
// 测试用可注入目录/时钟/数据源的独立实例。
type service struct {
	dir      string
	now      func() time.Time
	sleep    func(time.Duration)
	policy   func() (enabled bool, refresh, retry time.Duration)
	links    func() []string
	fetch    func(origin string) (body []byte, contentType, ext string, err error)
	interval time.Duration // 两次抓取之间的最小间隔

	mu      sync.Mutex
	loaded  bool
	records map[string]*record
	gen     atomic.Uint64
	// scanning 是扫描单飞标志：定时 sweep 与手动扫描互斥，
	// 任一扫描进行中时新的扫描请求直接放弃，避免对同一站点重复抓取。
	scanning atomic.Bool
	// 手动按钮的上次触发时间（mu 保护），两个按钮共享同一冷却；零值表示从未触发。
	lastManual time.Time
}

func newService(dir string, now func() time.Time, sleep func(time.Duration), fetch func(string) ([]byte, string, string, error)) *service {
	return &service{dir: dir, now: now, sleep: sleep, fetch: fetch, interval: time.Second, records: map[string]*record{}}
}

// originKey 取 sha256(origin) 前 16 位 hex，作为记录键、文件名前缀与 URL 段。
func originKey(origin string) string {
	sum := sha256.Sum256([]byte(origin))
	return hex.EncodeToString(sum[:8])
}

// originOf 规范化书签地址为 scheme://host[:port]；非 http/https 或无主机名的返回 false。
func originOf(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return "", false
	}
	port := u.Port()
	if port != "" && !((scheme == "http" && port == "80") || (scheme == "https" && port == "443")) {
		return scheme + "://" + host + ":" + port, true
	}
	return scheme + "://" + host, true
}

// Lookup 纯读查询本地缓存：不发请求、不调度。命中返回带版本号的本地地址。
func (s *service) lookup(rawURL string) (string, bool) {
	origin, ok := originOf(rawURL)
	if !ok {
		return "", false
	}
	s.ensureLoaded()
	key := originKey(origin)
	s.mu.Lock()
	defer s.mu.Unlock()
	rec := s.records[key]
	if rec == nil || rec.Failed || rec.File == "" {
		return "", false
	}
	return "/assets/favicons/" + key + "?v=" + strconv.FormatInt(rec.FetchedAt.Unix(), 10), true
}

// writeIconFile 落盘单个图标文件（0600）；目录不存在时按 0700 创建。
func writeIconFile(dir, name string, body []byte) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, filepath.Clean(name)), body, 0o600)
}

func removeIconFile(dir, name string) {
	_ = os.Remove(filepath.Join(dir, filepath.Clean(name)))
}

// recordByKey 供图标提供接口按 URL 段查询；key 必须先过 16 位 hex 校验。
func (s *service) recordByKey(key string) *record {
	s.ensureLoaded()
	s.mu.Lock()
	defer s.mu.Unlock()
	rec := s.records[key]
	if rec == nil {
		return nil
	}
	copy := *rec
	return &copy
}

func (s *service) iconPath(rec *record) string {
	return filepath.Join(s.dir, filepath.Clean(rec.File))
}

func (s *service) ensureLoaded() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadLocked()
}

// loadLocked 在持锁下保证 index.json 只读一次；目录或索引缺失按空缓存处理。
func (s *service) loadLocked() {
	if s.loaded {
		return
	}
	s.loaded = true
	data, err := os.ReadFile(filepath.Join(s.dir, "index.json"))
	if err != nil {
		return
	}
	var list []record
	if json.Unmarshal(data, &list) != nil {
		return
	}
	for i := range list {
		rec := list[i]
		if rec.Origin == "" {
			continue
		}
		s.records[originKey(rec.Origin)] = &rec
	}
}

// saveLocked 原子写 index.json（临时文件 + rename），目录 0700。
func (s *service) saveLocked() error {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	list := make([]record, 0, len(s.records))
	for _, rec := range s.records {
		list = append(list, *rec)
	}
	data, err := json.Marshal(list)
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.dir, "index.json.tmp")
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.dir, "index.json"))
}

// Lookup 查询默认存储；命中返回 /assets/favicons/<key>?v=<fetchedAt>。
func Lookup(rawURL string) (src string, ok bool) {
	return defaultService.lookup(rawURL)
}

// stats 统计当前记录：cached 只数有文件且未标记失败的，failed 数失败记录。
func (s *service) stats() (cached, failed int) {
	s.ensureLoaded()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, rec := range s.records {
		switch {
		case rec.Failed:
			failed++
		case rec.File != "":
			cached++
		}
	}
	return cached, failed
}

// Generation 每当图标被新增、替换或删除时加一；用于导航缓存键失效。
func Generation() uint64 {
	return defaultService.gen.Load()
}

// Stats 统计默认存储中已缓存与抓取失败的站点数，供设置页展示。
func Stats() (cached, failed int) {
	return defaultService.stats()
}
