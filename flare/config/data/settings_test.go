package data

import (
	"os"
	"testing"

	"github.com/soulteary/flare/config/model"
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

func TestGetAndSetWeatherAndLocation(t *testing.T) {
	t.Chdir(t.TempDir())
	targetEnable := false
	targetLocation := "地球"

	ok := UpdateWeatherAndLocation(targetEnable, targetLocation)
	if !ok {
		t.Fatal("UpdateWeatherAndLocation Error")
	}

	location, enable := GetLocationAndWeatherShow()
	if enable != targetEnable && location != targetLocation {
		t.Fatal("GetLocationAndWeatherShow Error")
	}

	filePath := getConfigPath("config")
	os.Remove(filePath)

	targetLocation = "火星"
	ok = UpdateLocation(targetLocation)
	if !ok {
		t.Fatal("UpdateLocation Error")
	}

	location, _ = GetLocationAndWeatherShow()
	if location != targetLocation {
		t.Fatal("GetLocationAndWeatherShow Error")
	}

	os.Remove(filePath)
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
