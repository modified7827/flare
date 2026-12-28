package data

import "strings"

// ValidBackgroundValue 校验背景图配置值：仅允许本站固定伺服路径或 http(s) URL，
// 禁止引号、反斜杠、括号、空白与控制字符——取值最终以无引号 url() 形式
// 写入 body 内联样式，这些字符会破坏语法或造成 CSS 注入。保存与渲染两侧共用。
func ValidBackgroundValue(v string) bool {
	if len(v) == 0 || len(v) > 2048 {
		return false
	}
	if strings.ContainsAny(v, "'\"\\<>() \t\r\n") {
		return false
	}
	if strings.HasPrefix(v, "/") {
		return v == "/background-image"
	}
	return strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://")
}

// UpdateBackgroundImage 持久化背景图配置（上传路径或外部 URL，空为清除）。
func UpdateBackgroundImage(value string) bool {
	settingsUpdateMu.Lock()
	defer settingsUpdateMu.Unlock()
	options, err := GetAllSettingsOptions()
	if err != nil {
		return false
	}
	options.BackgroundImage = value
	return saveAppConfigToYamlFile("config", options)
}
