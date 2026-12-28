package editor

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode"

	"github.com/modified7827/flare/internal/i18n"
)

func TestEditorMessagesHaveCompleteEnglishAndChineseBundles(t *testing.T) {
	for source := range editorMessages {
		if got := editorText("zh", source); got != source {
			t.Fatalf("Chinese message changed: %q => %q", source, got)
		}
		english := editorText("en", source)
		if strings.ContainsFunc(english, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
			t.Errorf("English translation missing for %q: %q", source, english)
		}
	}
	var messages map[string]string
	if err := json.Unmarshal([]byte(editorMessageJSON("en")), &messages); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"privacy.private", "privacy.inherited", "privacy.admin_only", "privacy.public_hint"} {
		if messages[key] != i18n.T("en", key) {
			t.Errorf("missing privacy client translation: %s", key)
		}
	}
	if messages["editor.save_changes"] != "Save changes" {
		t.Fatal("missing client translations")
	}
}

func TestEditorCompositeMessagesAreTranslated(t *testing.T) {
	for _, key := range editorCompositeMessages {
		for _, locale := range []string{"zh", "en"} {
			if got := i18n.T(locale, key); got == key || got == "" {
				t.Errorf("missing %s translation: %s", locale, key)
			}
		}
	}
}
