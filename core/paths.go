package core

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type Paths struct {
	Root, Runtime, Daemon, Logs, History, Backups, Profiles, Settings, Cache, Snapshot, AppLog string
}

const (
	settingsSchema         = 3
	defaultBackupRetention = 20
	maxBackupRetention     = 999
)

func ResolvePaths() (Paths, error) {
	customRoot := strings.TrimSpace(os.Getenv("MTGA_EXPORTER_DATA_DIR"))
	root := customRoot
	if root == "" {
		base := os.Getenv("LOCALAPPDATA")
		if base == "" {
			if runtime.GOOS == "windows" {
				return Paths{}, errors.New("LOCALAPPDATA is not available")
			}
			base = os.TempDir()
		}
		root = filepath.Join(base, AppName)
	}
	p := Paths{
		Root:     root,
		Runtime:  filepath.Join(root, "runtime"),
		Daemon:   filepath.Join(root, "runtime", "daemon"),
		Logs:     filepath.Join(root, "logs"),
		History:  filepath.Join(root, "history"),
		Backups:  filepath.Join(root, "backups"),
		Profiles: filepath.Join(root, "profiles"),
		Settings: filepath.Join(root, "settings.json"),
		Cache:    filepath.Join(root, "runtime", "scryfall_cache_v2.json"),
		Snapshot: filepath.Join(root, "history", "latest_snapshot.json"),
		AppLog:   filepath.Join(root, "logs", "export_"+time.Now().Format("2006-01-02")+".log"),
	}
	for _, d := range []string{p.Root, p.Runtime, p.Daemon, p.Logs, p.History, p.Backups, p.Profiles} {
		if err := os.MkdirAll(d, 0755); err != nil {
			return Paths{}, err
		}
	}

	if customRoot == "" {
		if exe, err := os.Executable(); err == nil {
			legacy := filepath.Join(filepath.Dir(exe), "runtime")
			if filepath.Clean(legacy) != filepath.Clean(p.Runtime) {
				_ = migrateLegacyRuntime(legacy, p.Runtime)
			}
		}
	}
	return p, nil
}

func DefaultProfiles() []Profile {
	return []Profile{
		{ID: "basic-printings", Name: "Basic — all printings", Builtin: true},
		{ID: "rich-printings", Name: "Rich — all printings", Builtin: true, Rich: true, Backup: true},
		{ID: "deckbuilding", Name: "Deckbuilding — aggregate by name", Builtin: true, Rich: true, Aggregate: true, Backup: true},
		{ID: "standard-deckbuilding", Name: "Standard deckbuilding", Builtin: true, Rich: true, Aggregate: true, Legality: "standard", Backup: true},
		{ID: "changes", Name: "Changes since previous export", Builtin: true, Rich: true, ChangesOnly: true, Timestamped: true, Backup: true},
	}
}

func DefaultSettings() Settings {
	out := "."
	if userProfile := strings.TrimSpace(os.Getenv("USERPROFILE")); userProfile != "" {
		out = filepath.Join(userProfile, "Desktop")
	}
	return Settings{
		Schema:            settingsSchema,
		OutputDir:         out,
		SelectedProfileID: "basic-printings",
		BackupRetention:   defaultBackupRetention,
		UpdateFeedURL:     UpdateFeedURL,
		AutoCheckUpdates:  true,
		Profiles:          DefaultProfiles(),
	}
}

func LoadSettings(p Paths) (Settings, error) {
	s := DefaultSettings()
	b, err := os.ReadFile(p.Settings)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err = json.Unmarshal(b, &s); err != nil {
		return DefaultSettings(), err
	}
	return normalizeSettings(s), nil
}

func SaveSettings(p Paths, s Settings) error {
	return AtomicJSON(p.Settings, normalizeSettings(s))
}

func normalizeSettings(settings Settings) Settings {
	defaults := DefaultSettings()
	settings.Schema = settingsSchema
	settings.OutputDir = strings.TrimSpace(settings.OutputDir)
	if settings.OutputDir == "" {
		settings.OutputDir = defaults.OutputDir
	}
	if settings.BackupRetention < 1 || settings.BackupRetention > maxBackupRetention {
		settings.BackupRetention = defaultBackupRetention
	}
	if strings.TrimSpace(settings.UpdateFeedURL) == "" {
		settings.UpdateFeedURL = UpdateFeedURL
	} else {
		settings.UpdateFeedURL = strings.TrimSpace(settings.UpdateFeedURL)
	}
	settings.SelectedProfileID = strings.TrimSpace(settings.SelectedProfileID)

	defaultProfiles := DefaultProfiles()
	reserved := make(map[string]Profile, len(defaultProfiles))
	for _, profile := range defaultProfiles {
		reserved[profile.ID] = profile
	}
	seen := make(map[string]bool, len(settings.Profiles)+len(defaultProfiles))
	profiles := make([]Profile, 0, len(settings.Profiles)+len(defaultProfiles))
	for _, profile := range settings.Profiles {
		profile.ID = strings.TrimSpace(profile.ID)
		profile.Name = strings.TrimSpace(profile.Name)
		if profile.ID == "" || profile.Name == "" || seen[profile.ID] {
			continue
		}
		if builtin, ok := reserved[profile.ID]; ok {
			profile = builtin
		} else {
			if profile.Legality == "" && profile.StandardOnly {
				profile.Legality = "standard"
			}
			profile.Legality = NormalizeLegality(profile.Legality)
			profile.StandardOnly = false
			profile.Builtin = false
		}
		seen[profile.ID] = true
		profiles = append(profiles, profile)
	}
	for _, profile := range defaultProfiles {
		if !seen[profile.ID] {
			seen[profile.ID] = true
			profiles = append(profiles, profile)
		}
	}
	settings.Profiles = profiles
	if !seen[settings.SelectedProfileID] {
		settings.SelectedProfileID = defaults.SelectedProfileID
	}
	return settings
}

func AtomicJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return AtomicWrite(path, b, 0644)
}

func PreserveInvalidFile(path string) (string, error) {
	backup := path + ".invalid-" + time.Now().Format("20060102-150405.000000000")
	if err := os.Rename(path, backup); err != nil {
		return "", err
	}
	return backup, nil
}

func AtomicWrite(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := atomicReplace(tmpPath, path); err != nil {
		return err
	}
	return nil
}

func migrateLegacyRuntime(src, dst string) error {
	if _, err := os.Stat(src); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		if _, err := os.Stat(target); err == nil {
			return nil
		} else if !os.IsNotExist(err) {
			return err
		}
		in, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return AtomicWrite(target, in, 0644)
	})
}
