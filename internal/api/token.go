package api

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/modified7827/flare/config/data"
)

// 令牌文件与 .flare-cookie-secret 同级（实例数据目录），不进 config.yml——
// 令牌不应随配置备份外发；FLARE_API_TOKEN 环境变量可固定覆盖。
const tokenFileName = ".flare-api-token"

var tokenMu sync.Mutex

func tokenFilePath() string {
	rootDir, err := os.Getwd()
	if err != nil {
		return tokenFileName
	}
	return filepath.Join(rootDir, tokenFileName)
}

func newToken() string {
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString(raw)
}

// resolveToken 返回当前生效令牌：env 优先，否则读/建持久化令牌文件。
func resolveToken() (string, error) {
	if env := strings.TrimSpace(os.Getenv("FLARE_API_TOKEN")); env != "" {
		return env, nil
	}
	tokenMu.Lock()
	defer tokenMu.Unlock()
	path := tokenFilePath()
	raw, err := os.ReadFile(path)
	if err == nil {
		if token := strings.TrimSpace(string(raw)); len(token) >= 16 {
			return token, nil
		}
	}
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	token := newToken()
	if token == "" {
		return "", os.ErrInvalid
	}
	if werr := os.WriteFile(path, []byte(token+"\n"), 0600); werr != nil {
		return "", werr
	}
	return token, nil
}

// Regenerate 仅对文件令牌生效；env 覆盖时返回 nil,false。
func Regenerate() (string, bool, error) {
	if strings.TrimSpace(os.Getenv("FLARE_API_TOKEN")) != "" {
		return "", false, nil
	}
	tokenMu.Lock()
	defer tokenMu.Unlock()
	token := newToken()
	if token == "" {
		return "", false, os.ErrInvalid
	}
	if err := os.WriteFile(tokenFilePath(), []byte(token+"\n"), 0600); err != nil {
		return "", false, err
	}
	return token, true, nil
}

// TokenForDisplay 给设置页展示用；env 覆盖时标注 env 来源。
func TokenForDisplay() (token string, fromEnv bool, err error) {
	if env := strings.TrimSpace(os.Getenv("FLARE_API_TOKEN")); env != "" {
		return env, true, nil
	}
	token, err = resolveToken()
	return token, false, err
}

// enabled 读取当前配置中的开放 API 开关。
func enabled() bool {
	options, err := data.GetAllSettingsOptions()
	if err != nil {
		return false
	}
	return options.EnableAPI
}

func tokenMatch(presented, expected string) bool {
	if presented == "" || expected == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(presented), []byte(expected)) == 1
}
