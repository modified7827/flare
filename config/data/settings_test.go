package data

import (
	"os"
	"testing"

	"github.com/modified7827/flare/config/model"
	"github.com/stretchr/testify/require"
)

func TestGetAndSetThemeName(t *testing.T) {
	t.Chdir(t.TempDir())
	const target = "test"
	UpdateThemeName(target)
	theme := GetThemeName()
	if theme != target {
		t.Fatal("GetThemeName Error")
	}

	filePath := getConfigPath("config")
	os.Remove(filePath)
}

func TestAccessSettingsRoundtrip(t *testing.T) {
	t.Chdir(t.TempDir())
	disable := true
	require.True(t, UpdateAccessSettings(&disable, "PRIVATE", 30, 24))
	opts, err := GetAllSettingsOptions()
	require.NoError(t, err)
	require.NotNil(t, opts.DisableLogin)
	require.True(t, *opts.DisableLogin)
	require.Equal(t, "PRIVATE", opts.Visibility)
	require.Equal(t, 30, opts.SessionIdleMinutes)
	require.Equal(t, 24, opts.SessionAbsoluteHours)
}
func TestSearchDisplayOptionsPersistThroughAppearance(t *testing.T) {
	t.Chdir(t.TempDir())
	options, err := GetAllSettingsOptions()
	if err != nil {
		t.Fatal(err)
	}
	options.ShowSearchComponent = true
	options.DisabledSearchAutoFocus = true
	if !UpdateAppearance(options) {
		t.Fatal("UpdateAppearance Error")
	}
	got, err := GetAllSettingsOptions()
	if err != nil {
		t.Fatal(err)
	}
	if !got.ShowSearchComponent || !got.DisabledSearchAutoFocus {
		t.Fatalf("search display options not persisted: %+v", got)
	}
}

func TestUpdateAppearance(t *testing.T) {
	t.Chdir(t.TempDir())
	const Title = "Test"
	var update model.Application
	update.Title = Title

	ok := UpdateAppearance(update)
	if !ok {
		t.Fatal("UpdateAppearance Error")
	}

	options, err := GetAllSettingsOptions()
	if err != nil {
		t.Fatalf("GetAllSettingsOptions: %v", err)
	}
	if options.Title != Title {
		t.Fatal("GetAllSettingsOptions Error")
	}

	filePath := getConfigPath("config")
	os.Remove(filePath)
}
