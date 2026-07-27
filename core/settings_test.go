package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultSettingsUsesSafeFallbackWithoutUserProfile(t *testing.T) {
	t.Setenv("USERPROFILE", "")
	if got := DefaultSettings().OutputDir; got != "." {
		t.Fatalf("default output directory = %q, want current directory", got)
	}
}

func TestNormalizeSettingsRepairsInvalidValues(t *testing.T) {
	settings := normalizeSettings(Settings{
		OutputDir:         " ",
		SelectedProfileID: " missing ",
		BackupRetention:   -1,
		UpdateFeedURL:     "  https://example.com/feed.json  ",
		Profiles: []Profile{
			{ID: "basic-printings", Name: "Modified", Rich: true},
			{ID: "custom", Name: " Custom ", StandardOnly: true},
			{ID: "custom", Name: "Duplicate"},
			{ID: "", Name: "Missing ID"},
		},
	})
	if settings.Schema != settingsSchema {
		t.Fatalf("schema = %d, want %d", settings.Schema, settingsSchema)
	}
	if settings.BackupRetention != defaultBackupRetention {
		t.Fatalf("retention = %d, want %d", settings.BackupRetention, defaultBackupRetention)
	}
	if settings.SelectedProfileID != "basic-printings" {
		t.Fatalf("selected profile = %q", settings.SelectedProfileID)
	}
	if settings.UpdateFeedURL != "https://example.com/feed.json" {
		t.Fatalf("update feed = %q", settings.UpdateFeedURL)
	}
	profiles := make(map[string]Profile, len(settings.Profiles))
	for _, profile := range settings.Profiles {
		if _, exists := profiles[profile.ID]; exists {
			t.Fatalf("duplicate profile ID %q", profile.ID)
		}
		profiles[profile.ID] = profile
	}
	builtin := profiles["basic-printings"]
	if !builtin.Builtin || builtin.Name != DefaultProfiles()[0].Name || builtin.Rich {
		t.Fatalf("reserved profile was not restored: %+v", builtin)
	}
	custom := profiles["custom"]
	if custom.Name != "Custom" || custom.Legality != "standard" || custom.StandardOnly || custom.Builtin {
		t.Fatalf("custom profile was not migrated: %+v", custom)
	}
}

func TestSaveAndLoadSettingsNormalizesData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	paths := Paths{Settings: path}
	settings := Settings{BackupRetention: maxBackupRetention + 1}
	if err := SaveSettings(paths, settings); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadSettings(paths)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.BackupRetention != defaultBackupRetention || len(loaded.Profiles) != len(DefaultProfiles()) {
		t.Fatalf("loaded settings were not normalized: %+v", loaded)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}

func TestPreserveInvalidFileMovesOriginal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte("{invalid"), 0644); err != nil {
		t.Fatal(err)
	}
	backup, err := PreserveInvalidFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("original file remains: %v", err)
	}
	data, err := os.ReadFile(backup)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "{invalid" {
		t.Fatalf("backup contains %q", data)
	}
}
