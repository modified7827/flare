package model

// Application Data Model
type Application struct {
	ConfigRevision          string           `yaml:"-"`
	AppVersion              string           `yaml:"AppVersion,omitempty"`
	ConfigVersionState      string           `yaml:"-"`
	Homepage                *HomepageOptions `yaml:"Homepage,omitempty"`
	Clock                   *ClockOptions    `yaml:"Clock,omitempty"`
	Title                   string           `yaml:"Title"`
	Footer                  string           `yaml:"Footer"`
	BackgroundImage         string           `yaml:"BackgroundImage"`
	Header                  string           `yaml:"Header,omitempty"`
	LoginFooter             string           `yaml:"LoginFooter,omitempty"`
	OpenAppNewTab           bool             `yaml:"OpenAppNewTab"`
	OpenBookmarkNewTab      bool             `yaml:"OpenBookmarkNewTab"`
	ShowTitle               bool             `yaml:"ShowTitle"`
	Greetings               string           `yaml:"Greetings"`
	ShowSearchComponent     bool             `yaml:"ShowSearchComponent"`
	DisabledSearchAutoFocus bool             `yaml:"DisabledSearchAutoFocus"`
	ShowDateTime            bool             `yaml:"ShowDateTime"`
	ShowApps                bool             `yaml:"ShowApps"`
	ShowBookmarks           bool             `yaml:"ShowBookmarks"`
	HideSettingsButton      bool             `yaml:"HideSettingButton"`
	HideVersion             bool             `yaml:"HideVersion"`
	HideHelpButton          bool             `yaml:"HideHelpButton"`
	Theme                   string           `yaml:"Theme"`
	ThemeMode               string           `yaml:"ThemeMode,omitempty"`
	AccentColor             string           `yaml:"AccentColor,omitempty"`
	EnableEncryptedLink     bool             `yaml:"EnableEncryptedLink"`
	IconMode                string           `yaml:"IconMode"`
	IconRefreshDays         int              `yaml:"IconRefreshDays,omitempty"`
	IconRetryHours          int              `yaml:"IconRetryHours,omitempty"`
	EnableAPI               bool             `yaml:"EnableAPI,omitempty"`
	Locale                  string           `yaml:"Locale"`
	// 访问策略（三层解析：环境变量显式 > config.yml > 内置默认）。
	// 指针/零值表示"未设置"，避免与老配置文件混淆默认值。
	DisableLogin         *bool  `yaml:"DisableLogin,omitempty"`
	Visibility           string `yaml:"Visibility,omitempty"`
	SessionIdleMinutes   int    `yaml:"SessionIdleMinutes,omitempty"`
	SessionAbsoluteHours int    `yaml:"SessionAbsoluteHours,omitempty"`
}
