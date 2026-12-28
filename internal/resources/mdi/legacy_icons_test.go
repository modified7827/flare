package mdi

import (
	"strings"
	"testing"
)

func TestLegacyIconsRemainUsableAfterUpgrade(t *testing.T) {
	newIconTestRouter(t)
	for name, oldPath := range legacyIconMap {
		// Existing files commonly use mixed-case MDI identifiers.
		input := strings.ToUpper(name)
		expected := iconMap[name]
		if expected == "" {
			expected = oldPath
		}
		if svg := GetIconSVGByName(input); !strings.Contains(svg, `d="`+expected+`"`) {
			t.Fatalf("legacy preview lost its path: %s", name)
		}
		if markup := GetIconByName(input); !strings.Contains(markup, `d="`+expected+`"`) {
			t.Fatalf("legacy inline icon missing: %s", name)
		}
		names, _ := SearchIconNames(input, 0, 48)
		found := false
		for _, result := range names {
			found = found || result == name
		}
		if !found {
			t.Fatalf("legacy icon cannot be selected in editor: %s", name)
		}
	}
}
