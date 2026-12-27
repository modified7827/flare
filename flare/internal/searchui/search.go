// Package searchui embeds the optional progressive search enhancement.
package searchui

import (
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"html/template"
	"strings"
)

//go:embed scripts/search.js
var source string

//go:embed scripts/shortcuts.js
var shortcutsSource string

//go:embed scripts/filter.js
var filterSource string

// html/template removes JavaScript comments. Hash the bytes it actually renders.
func normalize(source string) string {
	t := template.Must(template.New("search-source").Parse("<script>" + source + "</script>"))
	var out strings.Builder
	if err := t.Execute(&out, nil); err != nil {
		panic(err)
	}
	return strings.TrimSuffix(strings.TrimPrefix(out.String(), "<script>"), "</script>")
}

var script = normalize(source)
var shortcutsScript = normalize(shortcutsSource)
var filterScript = normalize(filterSource)

func Templates() string {
	return `{{define "search-hybrid-script"}}` + script + `{{end}}{{define "search-shortcuts-script"}}` + shortcutsScript + `{{end}}{{define "search-filter-script"}}` + filterScript + `{{end}}`
}

func hash(source string) string {
	sum := sha256.Sum256([]byte(source))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}

func Hash() string          { return hash(script) }
func ShortcutsHash() string { return hash(shortcutsScript) }
func FilterHash() string    { return hash(filterScript) }
