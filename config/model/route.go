package model

// Page Data Model
type Page struct {
	Title string `json:"Title"`
	Name  string `json:"Name"`
	Path  string `json:"Path"`
	Alias string `json:"Alias"`
}

// API Data Model
type API struct {
	Name  string `json:"Name"`
	Path  string `json:"Path"`
	Alias string `json:"Alias"`
}

// Route Map for Web Server
type RouteMaps struct {
	// Pages
	Home         Page `json:"Home"`
	Applications Page `json:"Applications"`
	Bookmarks    Page `json:"Bookmarks"`
	Help         Page `json:"Help"`
	Features     Page `json:"Features"`
	Guide        Page `json:"Guide"`
	Editor       Page `json:"Editor"`
	Icons        Page `json:"Icons"`
	Preview      Page `json:"Preview"`

	// Settings Pages
	Settings         Page `json:"Settings"`
	Theme            Page `json:"Theme"`
	Appearance       Page `json:"Appearance"`
	Advanced         Page `json:"Advanced"`
	SettingsHome     Page `json:"SettingsHome"`
	SettingsLayout   Page `json:"SettingsLayout"`
	SettingsBehavior Page `json:"SettingsBehavior"`
	SettingsIcons    Page `json:"SettingsIcons"`
	Links            Page `json:"Links"`
	AI               Page `json:"AI"`
	Account          Page `json:"Account"`
	Others           Page `json:"Others"`

	// Auth API
	Login  API `json:"Login"`
	Logout API `json:"Logout"`

	// Misc
	RedirHome   Page `json:"RedirHome"`
	RedirHelper API  `json:"RedirHelper"`
	HealthCheck API  `json:"HealthCheck"`
}
