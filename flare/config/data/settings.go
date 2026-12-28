package data

import (
	"sync"

	"github.com/soulteary/flare/config/model"
	"github.com/soulteary/flare/internal/clock"
	"github.com/soulteary/flare/internal/i18n"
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

func GetLocationAndWeatherShow() (string, bool) {
	options, err := GetAllSettingsOptions()
	if err != nil {
		return "", false
	}
	if options.WeatherLocation != nil {
		return options.WeatherLocation.String(), options.ShowWeather
	}
	return options.Location, options.ShowWeather
}

func UpdateWeatherAndLocation(enable bool, location string) bool {
	settingsUpdateMu.Lock()
	defer settingsUpdateMu.Unlock()
	options, err := GetAllSettingsOptions()
	if err != nil {
		return false
	}
	options.ShowWeather = enable
	options.Location = location
	options.WeatherLocation = nil
	return saveAppConfigToYamlFile("config", options)
}

func UpdateLocation(location string) bool {
	settingsUpdateMu.Lock()
	defer settingsUpdateMu.Unlock()
	options, err := GetAllSettingsOptions()
	if err != nil {
		return false
	}
	options.Location = location
	options.WeatherLocation = nil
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

// UpdateSelectedWeather atomically saves the display address and provider fields.
func UpdateSelectedWeather(enable bool, location *model.WeatherLocation) bool {
	settingsUpdateMu.Lock()
	defer settingsUpdateMu.Unlock()
	options, err := GetAllSettingsOptions()
	if err != nil {
		return false
	}
	options.ShowWeather = enable
	options.WeatherLocation = location
	if location != nil {
		options.Location = location.String()
	}
	return saveAppConfigToYamlFile("config", options)
}

// MigrateWeatherLocation never overwrites a concurrent manual selection.
func MigrateWeatherLocation(previous string, selected *model.WeatherLocation) bool {
	settingsUpdateMu.Lock()
	defer settingsUpdateMu.Unlock()
	options, err := GetAllSettingsOptions()
	if err != nil || selected == nil || options.WeatherLocation != nil || options.Location != previous {
		return false
	}
	options.Location = selected.String()
	options.WeatherLocation = selected
	return saveAppConfigToYamlFile("config", options)
}
