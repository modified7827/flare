package data

import (
	"os"
	"path/filepath"
	"sync"

	"go.yaml.in/yaml/v3"

	"github.com/modified7827/flare/internal/yamlutil"
)

// 死链检查结果缓存：按 URL 记录上次检查状态，增量扫描跳过 TTL 内的结果。
// 存储为数据目录下独立 linkcheck.yml——缓存损坏只意味着全量重查。
const (
	// LinkCheckCacheTTL 是增量缓存有效期；TTL 内 URL 不再重查。
	LinkCheckCacheTTL = 24 * 60 * 60 // 秒
	linkCheckMaxURLs  = 20000
)

// LinkCheckEntry 单条 URL 的检查结果。
type LinkCheckEntry struct {
	Code  int    `yaml:"code,omitempty"`
	Err   string `yaml:"err,omitempty"`
	At    int64  `yaml:"at"`
	Dead  bool   `yaml:"dead"`
	// Dismissed 用户移除标记（判错纠正）；扫描重写该 URL 结果时自然清除。
	Dismissed bool `yaml:"dismissed,omitempty"`
}

type linkCheckFile struct {
	Checked map[string]LinkCheckEntry `yaml:"checked,omitempty"`
}

var linkCheckMu sync.Mutex

func linkCheckPath() string {
	root, err := os.Getwd()
	if err != nil {
		return "linkcheck.yml"
	}
	return filepath.Join(root, "linkcheck.yml")
}

func loadLinkCheck() *linkCheckFile {
	f := &linkCheckFile{}
	raw, err := os.ReadFile(filepath.Clean(linkCheckPath()))
	if err != nil {
		return f
	}
	if err := yamlutil.UnmarshalStrict(raw, f); err != nil {
		return &linkCheckFile{}
	}
	return f
}

// LinkCheckCache 返回全部缓存结果的独立副本。
func LinkCheckCache() map[string]LinkCheckEntry {
	linkCheckMu.Lock()
	defer linkCheckMu.Unlock()
	f := loadLinkCheck()
	out := make(map[string]LinkCheckEntry, len(f.Checked))
	for u, e := range f.Checked {
		out[u] = e
	}
	return out
}

// SetLinkCheckDismissed 设置/清除单条 URL 的移除标记；无缓存记录时无操作。
func SetLinkCheckDismissed(url string, dismissed bool) bool {
	linkCheckMu.Lock()
	defer linkCheckMu.Unlock()
	f := loadLinkCheck()
	e, ok := f.Checked[url]
	if !ok {
		return false
	}
	e.Dismissed = dismissed
	f.Checked[url] = e
	raw, err := yaml.Marshal(f)
	if err != nil {
		return false
	}
	return atomicBookmarkWrite(linkCheckPath(), raw, 0600) == nil
}

// SaveLinkCheckResults 批量合并写入检查结果（扫描进度持久化）。
func SaveLinkCheckResults(results map[string]LinkCheckEntry) bool {
	if len(results) == 0 {
		return true
	}
	linkCheckMu.Lock()
	defer linkCheckMu.Unlock()
	f := loadLinkCheck()
	if f.Checked == nil {
		f.Checked = make(map[string]LinkCheckEntry)
	}
	for u, e := range results {
		f.Checked[u] = e
	}
	for u := range f.Checked {
		if len(f.Checked) <= linkCheckMaxURLs {
			break
		}
		delete(f.Checked, u)
	}
	raw, err := yaml.Marshal(f)
	if err != nil {
		return false
	}
	return atomicBookmarkWrite(linkCheckPath(), raw, 0600) == nil
}
