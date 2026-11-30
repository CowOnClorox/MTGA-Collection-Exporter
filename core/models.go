package core

import "time"

const (
	AppName       = "MTGA Collection Exporter"
	Publisher     = "CowOnClorox"
	ProjectURL    = "https://github.com/CowOnClorox/MTGA-Collection-Exporter"
	UpdateFeedURL = "https://github.com/CowOnClorox/MTGA-Collection-Exporter/releases/latest/download/update-manifest.json"
	CacheSchema   = 2
	DefaultPort   = 6842
	GitHubLatest  = "https://api.github.com/repos/frcaton/mtga-tracker-daemon/releases/latest"
	ScryfallCards = "https://api.scryfall.com/cards/collection"
	// ScryfallArenaCard is followed by an Arena card ID (grpId).
	ScryfallArenaCard = "https://api.scryfall.com/cards/arena/"
	ScryfallSets      = "https://api.scryfall.com/sets"
)

type OwnedCard struct {
	GrpID int `json:"grpId"`
	Owned int `json:"owned"`
}

type CardsResponse struct {
	Cards []OwnedCard `json:"cards"`
	Error string      `json:"error"`
}

type LocalCard struct {
	GrpID         int    `json:"grpId"`
	Title         string `json:"title"`
	ExpansionCode string `json:"expansionCode"`
}

type AllCardsResponse struct {
	Cards []LocalCard `json:"cards"`
	Error string      `json:"error"`
}

type StatusResponse struct {
	IsRunning     bool   `json:"isRunning"`
	DaemonVersion string `json:"daemonVersion"`
	Updating      bool   `json:"updating"`
	ProcessID     int    `json:"processId"`
	Error         string `json:"error"`
}

type Legality struct {
	Standard string `json:"standard"`
	Alchemy  string `json:"alchemy"`
	Explorer string `json:"explorer"`
	Historic string `json:"historic"`
	Timeless string `json:"timeless"`
	Brawl    string `json:"brawl"`
}

type CardMeta struct {
	ID              string    `json:"id"`
	ArenaID         int       `json:"arena_id,omitempty"`
	Name            string    `json:"name"`
	Set             string    `json:"set"`
	SetName         string    `json:"set_name"`
	CollectorNumber string    `json:"collector_number"`
	Rarity          string    `json:"rarity"`
	ManaCost        string    `json:"mana_cost"`
	CMC             float64   `json:"cmc"`
	Colors          []string  `json:"colors"`
	ColorIdentity   []string  `json:"color_identity"`
	TypeLine        string    `json:"type_line"`
	OracleText      string    `json:"oracle_text"`
	Legalities      Legality  `json:"legalities"`
	CachedAt        time.Time `json:"cached_at"`
}

type CacheFile struct {
	Schema       int                  `json:"schema"`
	UpdatedAt    time.Time            `json:"updated_at"`
	ByName       map[string]CardMeta  `json:"by_name"`
	ByArenaID    map[string]CardMeta  `json:"by_arena_id"`
	SetNames     map[string]string    `json:"set_names"`
	MissingNames map[string]time.Time `json:"missing_names"`
	// MissingArenaIDs records Arena IDs Scryfall did not recognise, so they
	// are not requested again on every export.
	MissingArenaIDs map[string]time.Time `json:"missing_arena_ids,omitempty"`
}

type Profile struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Builtin      bool   `json:"builtin"`
	Rich         bool   `json:"rich"`
	Aggregate    bool   `json:"aggregate"`
	Legality     string `json:"legality,omitempty"`
	StandardOnly bool   `json:"standard_only,omitempty"` // Migrated to Legality.
	ChangesOnly  bool   `json:"changes_only"`
	Timestamped  bool   `json:"timestamped"`
	Backup       bool   `json:"backup"`
}

type Settings struct {
	Schema            int       `json:"schema"`
	OutputDir         string    `json:"output_dir"`
	SelectedProfileID string    `json:"selected_profile_id"`
	BackupRetention   int       `json:"backup_retention"`
	UpdateFeedURL     string    `json:"update_feed_url"`
	AutoCheckUpdates  bool      `json:"auto_check_updates"`
	LastUpdateCheck   time.Time `json:"last_update_check"`
	LastOutputPath    string    `json:"last_output_path,omitempty"`
	Profiles          []Profile `json:"profiles"`
}

type SnapshotCard struct {
	ArenaID int    `json:"arena_id"`
	Name    string `json:"name"`
	Set     string `json:"set"`
	Owned   int    `json:"owned"`
}

type Snapshot struct {
	Schema      int                     `json:"schema"`
	CreatedAt   time.Time               `json:"created_at"`
	Printings   map[string]SnapshotCard `json:"printings"`
	TotalCopies int                     `json:"total_copies"`
	UniqueNames int                     `json:"unique_names"`
	ProfileID   string                  `json:"profile_id"`
	OutputFile  string                  `json:"output_file"`
}

type Change struct {
	ArenaID  int    `json:"arena_id"`
	Name     string `json:"name"`
	Set      string `json:"set"`
	Previous int    `json:"previous"`
	Current  int    `json:"current"`
	Delta    int    `json:"delta"`
	Kind     string `json:"kind"`
}

type Stats struct {
	UniquePrintings  int            `json:"unique_printings"`
	UniqueNames      int            `json:"unique_names"`
	TotalCopies      int            `json:"total_copies"`
	CompletePlaysets int            `json:"complete_playsets"`
	ByRarity         map[string]int `json:"by_rarity"`
	ByColor          map[string]int `json:"by_color"`
	BySet            map[string]int `json:"by_set"`
	StandardLegal    int            `json:"standard_legal"`
	MetadataExact    int            `json:"metadata_exact"`
	MetadataName     int            `json:"metadata_name"`
	MetadataMissing  int            `json:"metadata_missing"`
}

type ExportResult struct {
	OutputPath    string
	BackupPath    string
	SnapshotPath  string
	Stats         Stats
	Changes       []Change
	Warnings      []string
	DaemonVersion string
	NewPrintings  int
	NewMetadata   int
	CacheNames    int
	Duration      time.Duration
	// Rows, RowCopies and RowColors describe the rows written to the CSV,
	// after the profile's change, legality and aggregation filters.
	Rows      int
	RowCopies int
	RowColors map[string]int
}

type Progress struct {
	Percent int
	Stage   string
	Detail  string
}
