package data

import (
	"sync"

	"github.com/modified7827/flare/config/model"
	"github.com/modified7827/flare/internal/clock"
	"github.com/modified7827/flare/internal/i18n"
)

// settingsUpdateMu serializes read-modify-write operations within this process.
// Atomic file replacement alone prevents truncation, not lost updates between pages.
// This is not a cross-process lock or a merge strategy for concurrent edits of one section.
var settingsUpdateMu sync.Mutex

func GetThemeName() string {
	opts, err := GetAllSettingsOptions()
	if err != nil {
		return ""
	}
	return opts.Theme
}

func UpdateThemeName(theme string) bool {
	settingsUpdateMu.Lock()
	defer settingsUpdateMu.Unlock()
	options, err := GetAllSettingsOptions()
	if err != nil {
		return false
	}
	options.Theme = theme
	return saveAppConfigToYamlFile("config", options)
}

// GetThemeMode 返回界面明暗模式：auto（跟随系统，默认）、dark、light。
func GetThemeMode() string {
	opts, err := GetAllSettingsOptions()
	if err != nil {
		return "auto"
	}
	switch opts.ThemeMode {
	case "dark", "light":
		return opts.ThemeMode
	default:
		return "auto"
	}
}

func UpdateThemeMode(mode string) bool {
	switch mode {
	case "auto", "dark", "light":
	default:
		return false
	}
	settingsUpdateMu.Lock()
	defer settingsUpdateMu.Unlock()
	options, err := GetAllSettingsOptions()
	if err != nil {
		return false
	}
	options.ThemeMode = mode
	return saveAppConfigToYamlFile("config", options)
}

// GetDialogLayout 返回弹窗按钮布局：win（确定在左，默认）/ mac（确定在右）。
// 空值或非法值一律按 win 读取。
func GetDialogLayout() string {
	opts, err := GetAllSettingsOptions()
	if err != nil || opts.Homepage == nil {
		return "win"
	}
	if opts.Homepage.DialogLayout == "mac" {
		return "mac"
	}
	return "win"
}

// GetAccentColor 返回自定义强调色（#rrggbb 小写），空串表示使用内置默认色。
func GetAccentColor() string {
	opts, err := GetAllSettingsOptions()
	if err != nil {
		return ""
	}
	return opts.AccentColor
}

func UpdateAccentColor(color string) bool {
	settingsUpdateMu.Lock()
	defer settingsUpdateMu.Unlock()
	options, err := GetAllSettingsOptions()
	if err != nil {
		return false
	}
	options.AccentColor = color
	return saveAppConfigToYamlFile("config", options)
}

func GetAllSettingsOptions() (model.Application, error) {
	options, err := loadAppConfigFromYaml("config")
	if err != nil {
		return options, err
	}
	options.ConfigVersionState = ConfigurationVersionState(options.AppVersion)
	options.Locale = i18n.Normalize(options.Locale)
	return options, nil
}

// ReadExistingSettingsOptions is the read-only counterpart used by tentative
// buffered views. Missing settings return an error rather than initializing YAML.
func ReadExistingSettingsOptions() (model.Application, error) {
	options, err := loadExistingAppConfigFromYaml("config")
	if err != nil {
		return options, err
	}
	options.ConfigVersionState = ConfigurationVersionState(options.AppVersion)
	options.Locale = i18n.Normalize(options.Locale)
	return options, nil
}

func UpdateAppearance(update model.Application) bool {
	settingsUpdateMu.Lock()
	defer settingsUpdateMu.Unlock()
	if update.Homepage != nil && update.Homepage.Validate() != nil {
		return false
	}
	if update.Clock != nil && clock.Validate(*update.Clock) != nil {
		return false
	}
	options, err := GetAllSettingsOptions()
	if err != nil {
		return false
	}

	if update.Clock != nil {
		options.Clock = update.Clock
	}
	if update.Homepage != nil {
		options.Homepage = update.Homepage
	}
	options.Title = update.Title
	options.Footer = update.Footer
	options.Header = update.Header
	options.BackgroundImage = update.BackgroundImage
	options.OpenAppNewTab = update.OpenAppNewTab
	options.OpenBookmarkNewTab = update.OpenBookmarkNewTab
	options.ShowTitle = update.ShowTitle
	options.Greetings = update.Greetings
	options.ShowDateTime = update.ShowDateTime
	options.ShowApps = update.ShowApps
	options.ShowBookmarks = update.ShowBookmarks
	options.HideSettingsButton = update.HideSettingsButton
	options.HideHelpButton = update.HideHelpButton
	options.ShowSearchComponent = update.ShowSearchComponent
	options.DisabledSearchAutoFocus = update.DisabledSearchAutoFocus
	options.HideVersion = update.HideVersion
	if update.Locale != "" {
		locale, ok := i18n.ParseLocale(update.Locale)
		if !ok {
			return false
		}
		options.Locale = locale
	}

	return saveAppConfigToYamlFile("config", options)
}

// ReplaceSettings 整量替换式保存：调用方先读取 GetAllSettingsOptions 全量拷贝、
// 仅修改本页所属字段后回写，未触碰的字段随全量结构原样持久化——
// 拆分设置页后各页 POST 的唯一写入通道，杜绝「未提交字段被零值覆盖」。
func ReplaceSettings(options model.Application) bool {
	settingsUpdateMu.Lock()
	defer settingsUpdateMu.Unlock()
	if options.Homepage != nil && options.Homepage.Validate() != nil {
		return false
	}
	if options.Clock != nil && clock.Validate(*options.Clock) != nil {
		return false
	}
	return saveAppConfigToYamlFile("config", options)
}

// UpdateAdvancedAppearance saves the fields owned by the advanced settings page.
// 与基础外观页共享同一配置文件，只覆盖本页字段，其余保持原值。
func UpdateAdvancedAppearance(update model.Application) bool {
	settingsUpdateMu.Lock()
	defer settingsUpdateMu.Unlock()
	if update.Homepage != nil && update.Homepage.Validate() != nil {
		return false
	}
	if update.Clock != nil && clock.Validate(*update.Clock) != nil {
		return false
	}
	options, err := GetAllSettingsOptions()
	if err != nil {
		return false
	}

	if update.Clock != nil {
		options.Clock = update.Clock
	}
	if update.Homepage != nil {
		options.Homepage = update.Homepage
	}
	options.EnableEncryptedLink = update.EnableEncryptedLink
	options.IconMode = update.IconMode
	options.IconRefreshDays = update.IconRefreshDays
	options.IconRetryHours = update.IconRetryHours

	return saveAppConfigToYamlFile("config", options)
}

// UpdateAPIEnabled saves the third-party API switch owned by the AI settings page.
func UpdateAPIEnabled(enable bool) bool {
	settingsUpdateMu.Lock()
	defer settingsUpdateMu.Unlock()
	options, err := GetAllSettingsOptions()
	if err != nil {
		return false
	}
	options.EnableAPI = enable
	return saveAppConfigToYamlFile("config", options)
}

// UpdateAccessSettings 持久化访问策略（免密开关 / 站点可见性 / 会话时限）。
// disableLogin 为 nil 或 visibility 为空串表示该项由环境变量显式接管，
// config.yml 保持未设置；会话时限 0 表示恢复默认，负数表示保持既有
// 存储值不动（环境变量托管的字段不得被表单保存覆盖）。
func UpdateAccessSettings(disableLogin *bool, visibility string, idleMinutes, absoluteHours int) bool {
	settingsUpdateMu.Lock()
	defer settingsUpdateMu.Unlock()
	options, err := GetAllSettingsOptions()
	if err != nil {
		return false
	}
	options.DisableLogin = disableLogin
	options.Visibility = visibility
	if idleMinutes >= 0 {
		options.SessionIdleMinutes = idleMinutes
	}
	if absoluteHours >= 0 {
		options.SessionAbsoluteHours = absoluteHours
	}
	return saveAppConfigToYamlFile("config", options)
}

