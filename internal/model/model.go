// Package model holds the structs shared by the database and the native API: docs/architecture/contract.md §5.2.
package model

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type Library struct {
	ID         int64  `db:"id" json:"id"`
	Name       string `db:"name" json:"name"`
	Path       string `db:"path" json:"path"`
	Program    bool   `db:"program" json:"program"`
	CreatedAt  int64  `db:"created_at" json:"createdAt"`
	UpdatedAt  int64  `db:"updated_at" json:"updatedAt"`
	LastScanAt int64  `db:"last_scan_at" json:"lastScanAt"`
	RemovedAt  int64  `db:"removed_at" json:"removedAt"`
}

func (l *Library) Removed() bool { return l.RemovedAt != 0 }

type User struct {
	ID                string          `db:"id" json:"id"`
	Username          string          `db:"username" json:"username"`
	DisplayName       string          `db:"display_name" json:"displayName"`
	Email             string          `db:"email" json:"email"`
	PasswordEnc       string          `db:"password_enc" json:"-"`
	IsAdmin           bool            `db:"is_admin" json:"isAdmin"`
	CanManage         bool            `db:"can_manage" json:"canManage"`
	CanDownload       bool            `db:"can_download" json:"canDownload"`
	RestrictLibraries bool            `db:"restrict_libraries" json:"restrictLibraries"`
	LibraryIDs        []int64         `db:"-" json:"libraryIds"`
	LibraryFolders    []LibraryFolder `db:"-" json:"libraryFolders"`
	APIKeyHash        *string         `db:"api_key_hash" json:"-"`
	HasAPIKey         bool            `db:"-" json:"hasApiKey"`
	TOTPSecretEnc     string          `db:"totp_secret_enc" json:"-"`
	TOTPLastStep      int64           `db:"totp_last_step" json:"-"`
	AppPasswordEnc    string          `db:"app_password_enc" json:"-"`
	TwoFactor         bool            `db:"-" json:"twoFactor"`
	HasAppPassword    bool            `db:"-" json:"hasAppPassword"`
	CreatedAt         int64           `db:"created_at" json:"createdAt"`
	UpdatedAt         int64           `db:"updated_at" json:"updatedAt"`
	LastLoginAt       int64           `db:"last_login_at" json:"lastLoginAt"`
	LastSeenAt        int64           `db:"last_seen_at" json:"lastSeenAt"`
}

// Preferences are the settings a user has on every device: what the queue and the recommendations leave out.
type Preferences struct {
	SkipLongTracks    bool  `db:"skip_long_tracks" json:"skipLongTracks"`
	LongTrackMinutes  int   `db:"long_track_minutes" json:"longTrackMinutes"`
	SkipInstrumentals bool  `db:"skip_instrumentals" json:"skipInstrumentals"`
	UpdatedAt         int64 `db:"updated_at" json:"updatedAt"` // 0 = never saved
}

func DefaultPreferences() Preferences {
	return Preferences{SkipLongTracks: true, LongTrackMinutes: 10, SkipInstrumentals: true}
}

type LibraryFolder struct {
	LibraryID int64  `db:"library_id" json:"libraryId"`
	Path      string `db:"path" json:"path"`
}

func (u *User) CanEdit() bool { return u != nil && (u.IsAdmin || u.CanManage) }

func (u *User) HasDownloadRole() bool { return u != nil && (u.IsAdmin || u.CanDownload) }

func (u *User) MayDownload(s Settings) bool { return u.HasDownloadRole() && s.EnableDownloads }

func (u *User) RestrictedLibraries() ([]int64, []LibraryFolder, bool) {
	if u == nil || u.CanEdit() || !u.RestrictLibraries {
		return nil, nil, false
	}
	return u.LibraryIDs, u.LibraryFolders, true
}

func (u *User) ReadableLibraries() []int64 {
	ids := slices.Clone(u.LibraryIDs)
	for _, f := range u.LibraryFolders {
		ids = append(ids, f.LibraryID)
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

func (u *User) NormalizeLibraries() {
	if u.CanEdit() {
		u.RestrictLibraries = false
	}
	if !u.RestrictLibraries {
		u.LibraryIDs, u.LibraryFolders = []int64{}, []LibraryFolder{}
		return
	}
	ids := slices.Clone(u.LibraryIDs)
	slices.Sort(ids)
	u.LibraryIDs = slices.Compact(ids)
	if u.LibraryIDs == nil {
		u.LibraryIDs = []int64{}
	}
	folders := make([]LibraryFolder, 0, len(u.LibraryFolders))
	for _, f := range u.LibraryFolders {
		if p, ok := CleanFolderPath(f.Path); ok {
			f.Path = p
		}
		folders = append(folders, f)
	}
	slices.SortFunc(folders, func(a, b LibraryFolder) int {
		return cmp.Or(cmp.Compare(a.LibraryID, b.LibraryID), strings.Compare(a.Path, b.Path))
	})
	kept := folders[:0]
	for _, f := range folders {
		if slices.Contains(u.LibraryIDs, f.LibraryID) {
			continue
		}
		// Siblings sort in between ("a" < "a b" < "a/x"), so compare with every kept folder.
		if slices.ContainsFunc(kept, func(k LibraryFolder) bool { return k.Contains(f.LibraryID, f.Path) }) {
			continue
		}
		kept = append(kept, f)
	}
	u.LibraryFolders = kept
}

func (f LibraryFolder) Contains(libraryID int64, dir string) bool {
	return f.LibraryID == libraryID && (dir == f.Path || strings.HasPrefix(dir, f.Path+"/"))
}

const maxFolderPath = 1024

func CleanFolderPath(p string) (string, bool) {
	p = strings.Trim(strings.ReplaceAll(strings.TrimSpace(p), `\`, "/"), "/")
	if p == "" || len(p) > maxFolderPath || !utf8.ValidString(p) {
		return p, false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." || strings.ContainsFunc(seg, unicode.IsControl) {
			return p, false
		}
	}
	return p, true
}

func (u *User) Fill() {
	u.HasAPIKey = u.APIKeyHash != nil && *u.APIKeyHash != ""
	u.TwoFactor = u.TOTPSecretEnc != ""
	u.HasAppPassword = u.AppPasswordEnc != ""
	if u.LibraryIDs == nil {
		u.LibraryIDs = []int64{}
	}
	if u.LibraryFolders == nil {
		u.LibraryFolders = []LibraryFolder{}
	}
}

type Track struct {
	ID            string   `db:"id" json:"id"`
	LibraryID     int64    `db:"library_id" json:"libraryId"`
	Path          string   `db:"path" json:"path"`
	Dir           string   `db:"dir" json:"dir"`
	Filename      string   `db:"filename" json:"filename"`
	Suffix        string   `db:"suffix" json:"suffix"`
	Size          int64    `db:"size" json:"size"`
	Mtime         int64    `db:"mtime" json:"mtime"`
	Title         string   `db:"title" json:"title"`
	Album         string   `db:"album" json:"album"`
	Artist        string   `db:"artist" json:"artist"`
	AlbumArtist   string   `db:"album_artist" json:"albumArtist"`
	AlbumID       string   `db:"album_id" json:"albumId"`
	ArtistID      string   `db:"artist_id" json:"artistId"`
	AlbumArtistID string   `db:"album_artist_id" json:"albumArtistId"`
	TrackNumber   int      `db:"track_number" json:"trackNumber"`
	TrackTotal    int      `db:"track_total" json:"trackTotal"`
	DiscNumber    int      `db:"disc_number" json:"discNumber"`
	DiscTotal     int      `db:"disc_total" json:"discTotal"`
	DiscSubtitle  string   `db:"disc_subtitle" json:"discSubtitle"`
	Year          int      `db:"year" json:"year"`
	Date          string   `db:"date" json:"date"`
	ReleaseDate   string   `db:"-" json:"releaseDate"`
	OriginalYear  int      `db:"original_year" json:"originalYear"`
	Genre         string   `db:"genre" json:"genre"`
	Genres        []string `db:"-" json:"genres"`
	Composer      string   `db:"composer" json:"composer"`
	Comment       string   `db:"comment" json:"comment"`
	Lyrics        string   `db:"lyrics" json:"-"`
	HasLrc        bool     `db:"has_lrc" json:"hasLrc"`
	BPM           int      `db:"bpm" json:"bpm"`
	Compilation   bool     `db:"compilation" json:"compilation"`
	Duration      float64  `db:"duration" json:"duration"`
	Bitrate       int      `db:"bitrate" json:"bitrate"`
	SampleRate    int      `db:"sample_rate" json:"sampleRate"`
	BitDepth      int      `db:"bit_depth" json:"bitDepth"`
	Channels      int      `db:"channels" json:"channels"`
	Codec         string   `db:"codec" json:"codec"`
	Lossless      bool     `db:"-" json:"lossless"`
	Instrumental  bool     `db:"-" json:"instrumental"`
	HasCover      bool     `db:"has_cover" json:"hasCover"`
	CoverHash     string   `db:"cover_hash" json:"-"`

	RGTrackGain  *float64 `db:"rg_track_gain" json:"rgTrackGain"`
	RGTrackPeak  *float64 `db:"rg_track_peak" json:"rgTrackPeak"`
	RGAlbumGain  *float64 `db:"rg_album_gain" json:"rgAlbumGain"`
	RGAlbumPeak  *float64 `db:"rg_album_peak" json:"rgAlbumPeak"`
	MeasuredGain *float64 `db:"measured_gain" json:"-"`
	MeasuredPeak *float64 `db:"measured_peak" json:"-"`

	MbzTrackID       string `db:"mbz_track_id" json:"mbzTrackId"`
	MbzAlbumID       string `db:"mbz_album_id" json:"mbzAlbumId"`
	MbzArtistID      string `db:"mbz_artist_id" json:"mbzArtistId"`
	MbzAlbumArtistID string `db:"mbz_album_artist_id" json:"mbzAlbumArtistId"`
	SortTitle        string `db:"sort_title" json:"sortTitle"`
	SortAlbum        string `db:"sort_album" json:"sortAlbum"`
	SortArtist       string `db:"sort_artist" json:"sortArtist"`
	SortAlbumArtist  string `db:"sort_album_artist" json:"sortAlbumArtist"`
	SearchText       string `db:"search_text" json:"-"`
	SearchReadings   string `db:"search_readings" json:"-"`
	Missing          bool   `db:"missing" json:"missing"`
	CreatedAt        int64  `db:"created_at" json:"createdAt"`
	UpdatedAt        int64  `db:"updated_at" json:"updatedAt"`

	AlbumArtistTag string `db:"album_artist_tag" json:"-"`

	Artists      []ArtistRef `db:"-" json:"artists"`
	AlbumArtists []ArtistRef `db:"-" json:"albumArtists"`
	ArtistLinks  string      `db:"artist_links" json:"-"`

	StarredAt *int64 `db:"starred_at" json:"starredAt"`
	Rating    int    `db:"rating" json:"rating"`
	PlayCount int    `db:"play_count" json:"playCount"`
	PlayedAt  int64  `db:"played_at" json:"playedAt"`

	HasEmbeddedLyrics bool   `db:"has_embedded_lyrics" json:"-"`
	AlbumUpdatedAt    int64  `db:"album_updated_at" json:"-"`
	CoverRef          string `db:"cover_ref" json:"-"`

	Program bool `db:"program" json:"program"`

	SegmentCount int    `db:"segment_count" json:"segmentCount"`
	SegmentsSig  string `db:"segments_sig" json:"-"`

	Starred     bool   `db:"-" json:"starred"`
	CoverArt    string `db:"-" json:"coverArt"`
	ContentType string `db:"-" json:"contentType"`
	HasLyrics   bool   `db:"-" json:"hasLyrics"`
}

func (t *Track) Fill() {
	t.Genres = SplitGenre(t.Genre)
	t.Starred = t.StarredAt != nil
	t.HasLyrics = t.Lyrics != "" || t.HasEmbeddedLyrics || t.HasLrc
	if t.Lyrics != "" {
		t.HasEmbeddedLyrics = true
	}
}

// Never embed Track or EditLogEntry in a JSON struct: this promoted method would drop the outer fields.
func (t Track) MarshalJSON() ([]byte, error) {
	type plain Track
	p := plain(t)
	if p.Genres == nil {
		p.Genres = SplitGenre(p.Genre)
	}
	if p.Artists == nil {
		p.Artists = SingleArtist(p.ArtistID, p.Artist)
	}
	if p.AlbumArtists == nil {
		p.AlbumArtists = SingleArtist(p.AlbumArtistID, p.AlbumArtist)
	}
	return json.Marshal(p)
}

type ArtistRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func SingleArtist(id, name string) []ArtistRef {
	if id == "" && name == "" {
		return []ArtistRef{}
	}
	return []ArtistRef{{ID: id, Name: name}}
}

func ArtistNames(refs []ArtistRef) []string {
	out := make([]string, len(refs))
	for i, r := range refs {
		out[i] = r.Name
	}
	return out
}

const GenreJoiner = "; "

func SplitGenre(s string) []string {
	out := []string{}
	for _, g := range strings.Split(s, ";") {
		if g = strings.TrimSpace(g); g != "" {
			out = append(out, g)
		}
	}
	return out
}

type Album struct {
	ID             string  `db:"id" json:"id"`
	LibraryID      int64   `db:"library_id" json:"libraryId"`
	Name           string  `db:"name" json:"name"`
	SortName       string  `db:"sort_name" json:"sortName"`
	AlbumArtist    string  `db:"album_artist" json:"artist"`
	AlbumArtistID  string  `db:"album_artist_id" json:"artistId"`
	Year           int     `db:"year" json:"year"`
	ReleaseDate    string  `db:"release_date" json:"releaseDate"`
	Genre          string  `db:"genre" json:"genre"`
	Compilation    bool    `db:"compilation" json:"compilation"`
	SongCount      int     `db:"song_count" json:"songCount"`
	DiscCount      int     `db:"disc_count" json:"discCount"`
	Duration       float64 `db:"duration" json:"duration"`
	Size           int64   `db:"size" json:"size"`
	CoverPath      string  `db:"cover_path" json:"-"`
	CoverTrackID   string  `db:"cover_track_id" json:"-"`
	MbzAlbumID     string  `db:"mbz_album_id" json:"mbzAlbumId"`
	SearchText     string  `db:"search_text" json:"-"`
	SearchReadings string  `db:"search_readings" json:"-"`
	CreatedAt      int64   `db:"created_at" json:"createdAt"`
	UpdatedAt      int64   `db:"updated_at" json:"updatedAt"`

	StarredAt *int64 `db:"starred_at" json:"starredAt"`
	Rating    int    `db:"rating" json:"rating"`
	PlayCount int    `db:"play_count" json:"playCount"`
	PlayedAt  int64  `db:"played_at" json:"playedAt"`

	Program bool `db:"program" json:"program"`

	Artists     []ArtistRef `db:"-" json:"artists"`
	ArtistLinks string      `db:"artist_links" json:"-"`

	Starred  bool   `db:"-" json:"starred"`
	CoverArt string `db:"-" json:"coverArt"`
}

type DiscArt struct {
	Disc     int    `db:"disc" json:"disc"`
	Path     string `db:"path" json:"-"`
	CoverArt string `db:"-" json:"coverArt"`
}

func (a *Album) Fill() {
	a.Starred = a.StarredAt != nil
	if len(a.Artists) == 0 {
		a.Artists = SingleArtist(a.AlbumArtistID, a.AlbumArtist)
	}
}

type Artist struct {
	ID             string `db:"id" json:"id"`
	Name           string `db:"name" json:"name"`
	SortName       string `db:"sort_name" json:"sortName"`
	IndexKey       string `db:"index_key" json:"indexKey"`
	AlbumCount     int    `db:"album_count" json:"albumCount"`
	SongCount      int    `db:"song_count" json:"songCount"`
	MbzArtistID    string `db:"mbz_artist_id" json:"mbzArtistId"`
	ImagePath      string `db:"image_path" json:"-"`
	SearchText     string `db:"search_text" json:"-"`
	SearchReadings string `db:"search_readings" json:"-"`
	CreatedAt      int64  `db:"created_at" json:"createdAt"`
	UpdatedAt      int64  `db:"updated_at" json:"updatedAt"`

	StarredAt *int64 `db:"starred_at" json:"starredAt"`
	Rating    int    `db:"rating" json:"rating"`
	PlayCount int    `db:"play_count" json:"playCount"`
	PlayedAt  int64  `db:"played_at" json:"playedAt"`

	Starred  bool   `db:"-" json:"starred"`
	CoverArt string `db:"-" json:"coverArt"`
}

func (a *Artist) Fill() { a.Starred = a.StarredAt != nil }

type ArtistMember struct {
	Artist
	HasPage bool `json:"hasPage"`
}

type ArtistGroup struct {
	ArtistMember
	Members []ArtistMember `json:"members"`
}

type ArtistAliases struct {
	Name    string   `json:"name"`
	Aliases []string `json:"aliases"`
	Display string   `json:"display"`
}

type MergedArtist struct {
	ArtistMember
	Names ArtistAliases `json:"names"`
}

type ArtistLetter struct {
	Key    string `db:"key" json:"key"`
	Count  int    `db:"count" json:"count"`
	Offset int    `db:"-" json:"offset"`
}

type Genre struct {
	ID         string `db:"id" json:"id"`
	Name       string `db:"name" json:"name"`
	SongCount  int    `db:"song_count" json:"songCount"`
	AlbumCount int    `db:"album_count" json:"albumCount"`
}

type Year struct {
	Year       int `db:"year" json:"year"`
	SongCount  int `db:"song_count" json:"songCount"`
	AlbumCount int `db:"album_count" json:"albumCount"`
}

type Playlist struct {
	ID              string  `db:"id" json:"id"`
	Name            string  `db:"name" json:"name"`
	Comment         string  `db:"comment" json:"comment"`
	OwnerID         string  `db:"owner_id" json:"ownerId"`
	OwnerName       string  `db:"owner_name" json:"ownerName"`
	Public          bool    `db:"public" json:"public"`
	SongCount       int     `db:"song_count" json:"songCount"`
	Duration        float64 `db:"duration" json:"duration"`
	CreatedAt       int64   `db:"created_at" json:"createdAt"`
	UpdatedAt       int64   `db:"updated_at" json:"updatedAt"`
	CoverArt        string  `db:"-" json:"coverArt"`
	Version         string  `db:"-" json:"version,omitempty"`
	AlbumsUpdatedAt int64   `db:"albums_updated_at" json:"-"`
}

type PlayQueue struct {
	TrackIDs     []string `json:"trackIds"`
	CurrentID    string   `json:"currentId"`
	PositionMs   int64    `json:"positionMs"`
	ChangedBy    string   `json:"changedBy"`
	UpdatedAt    int64    `json:"updatedAt"`
	Segments     []int    `json:"segments"`
	CurrentIndex int      `json:"-"`
}

type Loudness struct {
	Gain  float64   `db:"gain" json:"gain"`
	Peak  float64   `db:"peak" json:"peak"`
	Sound SoundSpan `db:"sound" json:"sound,omitzero"`
}

type SoundSpan struct {
	Start float64 `db:"start" json:"start"`
	Rise  float64 `db:"rise" json:"rise"`
	Fall  float64 `db:"fall" json:"fall"`
	End   float64 `db:"end" json:"end"`
}

type Segment struct {
	Position     int    `db:"position" json:"position"`
	StartMs      int64  `db:"start_ms" json:"startMs"`
	EndMs        int64  `db:"end_ms" json:"endMs"`
	Title        string `db:"title" json:"title"`
	Artist       string `db:"artist" json:"artist"`
	Instrumental bool   `db:"-" json:"instrumental"`
}

func (q *PlayQueue) CurrentPos() int {
	if q.CurrentIndex >= 0 && q.CurrentIndex < len(q.TrackIDs) && q.TrackIDs[q.CurrentIndex] == q.CurrentID {
		return q.CurrentIndex
	}
	for i, id := range q.TrackIDs {
		if id == q.CurrentID {
			return i
		}
	}
	return -1
}

type ProgramFolder struct {
	LibraryID int64  `db:"library_id" json:"libraryId"`
	Path      string `db:"path" json:"path"`
	CreatedAt int64  `db:"created_at" json:"createdAt"`
}

type Bookmark struct {
	TrackID    string `db:"track_id" json:"trackId"`
	PositionMs int64  `db:"position_ms" json:"positionMs"`
	Comment    string `db:"comment" json:"comment"`
	CreatedAt  int64  `db:"created_at" json:"createdAt"`
	UpdatedAt  int64  `db:"updated_at" json:"updatedAt"`
}

type RadioStation struct {
	ID          string `db:"id" json:"id"`
	Name        string `db:"name" json:"name"`
	StreamURL   string `db:"stream_url" json:"streamUrl"`
	HomepageURL string `db:"homepage_url" json:"homepageUrl"`
	CreatedAt   int64  `db:"created_at" json:"createdAt"`
	UpdatedAt   int64  `db:"updated_at" json:"updatedAt"`
}

type EditLogEntry struct {
	ID        int64           `db:"id" json:"id"`
	UserID    string          `db:"user_id" json:"userId"`
	Username  string          `db:"username" json:"username"`
	Action    string          `db:"action" json:"action"`
	TrackID   string          `db:"track_id" json:"trackId"`
	Path      string          `db:"path" json:"path"`
	Details   json.RawMessage `db:"details" json:"details"`
	CreatedAt int64           `db:"created_at" json:"createdAt"`
}

func (e EditLogEntry) MarshalJSON() ([]byte, error) {
	type plain EditLogEntry
	p := plain(e)
	if len(p.Details) == 0 || !json.Valid(p.Details) {
		p.Details = json.RawMessage("{}")
	}
	return json.Marshal(p)
}

type TrashEntry struct {
	ID           string `db:"id" json:"id"`
	LibraryID    int64  `db:"library_id" json:"libraryId"`
	OriginalPath string `db:"original_path" json:"originalPath"`
	TrashPath    string `db:"trash_path" json:"trashPath"`
	Size         int64  `db:"size" json:"size"`
	Title        string `db:"title" json:"title"`
	Artist       string `db:"artist" json:"artist"`
	Album        string `db:"album" json:"album"`
	TrackID      string `db:"track_id" json:"trackId"`
	DeletedBy    string `db:"deleted_by" json:"deletedBy"`
	DeletedAt    int64  `db:"deleted_at" json:"deletedAt"`
}

type Session struct {
	TokenHash  string `db:"token_hash" json:"-"`
	UserID     string `db:"user_id" json:"userId"`
	UserAgent  string `db:"user_agent" json:"userAgent"`
	DeviceName string `db:"device_name" json:"deviceName"`
	IP         string `db:"ip" json:"ip"`
	CreatedAt  int64  `db:"created_at" json:"createdAt"`
	LastSeenAt int64  `db:"last_seen_at" json:"lastSeenAt"`
	ExpiresAt  int64  `db:"expires_at" json:"expiresAt"`
}

type SessionInfo struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	IP         string `json:"ip"`
	CreatedAt  int64  `json:"createdAt"`
	LastSeenAt int64  `json:"lastSeenAt"`
	ExpiresAt  int64  `json:"expiresAt"`
	Current    bool   `json:"current"`
}

type Settings struct {
	ScanInterval          string `json:"scanInterval"`
	ScanOnStart           bool   `json:"scanOnStart"`
	GenreSeparators       string `json:"genreSeparators"`
	ArtistSeparators      string `json:"artistSeparators"`
	ArtistSplitExceptions string `json:"artistSplitExceptions"`
	IgnoredArticles       string `json:"ignoredArticles"`
	CoverArtFiles         string `json:"coverArtFiles"`
	LyricsPriority        string `json:"lyricsPriority"`
	TranscodeFormat       string `json:"transcodeFormat"`
	TranscodeBitrate      int    `json:"transcodeBitrate"`
	RenamePattern         string `json:"renamePattern"`
	OrganizeByTags        bool   `json:"organizeByTags"`
	ReviewDownloads       bool   `json:"reviewDownloads"`
	FixEncodingOnScan     bool   `json:"fixEncodingOnScan"`
	EnableDownloads       bool   `json:"enableDownloads"`
	OnlineMetadata        bool   `json:"onlineMetadata"`
	OnlineMetadataChinaIP bool   `json:"onlineMetadataChinaIp"`
	YtdlpEnabled          bool   `json:"ytdlpEnabled"`
	YtdlpBilibiliRefresh  bool   `json:"ytdlpBilibiliRefresh"`
	LxSourcesEnabled      bool   `json:"lxSourcesEnabled"`
	LxSourceMode          string `json:"lxSourceMode"`
	LxSourceID            string `json:"lxSourceId"`
	LastfmEnabled         bool   `json:"lastfmEnabled"`
	ListenBrainzEnabled   bool   `json:"listenBrainzEnabled"`
}

const (
	LyricsPriorityLRC      = "lrc"
	LyricsPriorityEmbedded = "embedded"
)

const (
	LxSourceModeAuto  = "auto"
	LxSourceModeFixed = "fixed"
)

type LxSource struct {
	ID               string `db:"id"`
	Name             string `db:"name"`
	Description      string `db:"description"`
	Version          string `db:"version"`
	Author           string `db:"author"`
	Homepage         string `db:"homepage"`
	SourceURL        string `db:"source_url"`
	Script           string `db:"script"`
	ScriptHash       string `db:"script_hash"`
	ScriptSize       int    `db:"script_size"`
	Enabled          bool   `db:"enabled"`
	Position         int    `db:"position"`
	AllowUpdateAlert bool   `db:"allow_update_alert"`
	Platforms        string `db:"platforms"`
	LastError        string `db:"last_error"`
	LoadedAt         int64  `db:"loaded_at"`
	UpdateLog        string `db:"update_log"`
	UpdateURL        string `db:"update_url"`
	UpdateAt         int64  `db:"update_at"`
	CreatedAt        int64  `db:"created_at"`
	UpdatedAt        int64  `db:"updated_at"`
}

const (
	PlayOriginUnknown = ""
	PlayOriginUser    = "user"
	PlayOriginAuto    = "auto"
	PlayOriginMix     = "mix"
	PlayOriginPicks   = "picks"
)

func PlayOrigin(reported string) string {
	switch reported {
	case PlayOriginUser, PlayOriginAuto, PlayOriginMix, PlayOriginPicks:
		return reported
	}
	return PlayOriginUnknown
}

type Play struct {
	ID          int64   `db:"id" json:"id"`
	TrackID     string  `db:"track_id" json:"trackId"`
	PlayedAt    int64   `db:"played_at" json:"playedAt"`
	Client      string  `db:"client" json:"client"`
	Title       string  `db:"title" json:"title"`
	Artist      string  `db:"artist" json:"artist"`
	Album       string  `db:"album" json:"album"`
	AlbumArtist string  `db:"album_artist" json:"albumArtist"`
	ArtistID    string  `db:"artist_id" json:"artistId"`
	AlbumID     string  `db:"album_id" json:"albumId"`
	Duration    float64 `db:"duration" json:"duration"`
	Track       *Track  `db:"-" json:"track"`
}

const (
	ScrobbleLastfm       = "lastfm"
	ScrobbleListenBrainz = "listenbrainz"
)

type ScrobbleAccount struct {
	UserID        string `db:"user_id"`
	Service       string `db:"service"`
	Username      string `db:"username"`
	CredentialEnc string `db:"credential_enc"`
	Enabled       bool   `db:"enabled"`
	LastError     string `db:"last_error"`
	LastErrorAt   int64  `db:"last_error_at"`
	LastSentAt    int64  `db:"last_sent_at"`
	CreatedAt     int64  `db:"created_at"`
	UpdatedAt     int64  `db:"updated_at"`
}

type QueuedScrobble struct {
	ID            int64   `db:"id"`
	UserID        string  `db:"user_id"`
	Service       string  `db:"service"`
	TrackID       string  `db:"track_id"`
	Title         string  `db:"title"`
	Artist        string  `db:"artist"`
	Album         string  `db:"album"`
	AlbumArtist   string  `db:"album_artist"`
	TrackNumber   int     `db:"track_number"`
	Duration      float64 `db:"duration"`
	MbzTrackID    string  `db:"mbz_track_id"`
	PlayedAt      int64   `db:"played_at"`
	Attempts      int     `db:"attempts"`
	NextAttemptAt int64   `db:"next_attempt_at"`
	LastError     string  `db:"last_error"`
	CreatedAt     int64   `db:"created_at"`
}

// Has to equal the text migration 0021_default_artist_separators stores.
const DefaultArtistSeparators = "/ 、 ; ； & feat. ft."

func DefaultSettings(scanInterval time.Duration) Settings {
	return Settings{
		ScanInterval:          FormatDuration(scanInterval),
		GenreSeparators:       ";/,",
		ArtistSeparators:      DefaultArtistSeparators,
		ArtistSplitExceptions: "",
		IgnoredArticles:       "The El La Los Las Le Les",
		CoverArtFiles:         "cover.*,folder.*,front.*,album.*,albumart*.*",
		LyricsPriority:        LyricsPriorityLRC,
		TranscodeFormat:       "mp3",
		TranscodeBitrate:      192,
		RenamePattern:         "{albumartist}/{album}/[{disc}-]{track:2} {title}",
		OrganizeByTags:        true,
		ReviewDownloads:       true,
		FixEncodingOnScan:     true,
		EnableDownloads:       true,
		OnlineMetadata:        false,
		OnlineMetadataChinaIP: false,
		YtdlpEnabled:          false,
		YtdlpBilibiliRefresh:  true,
		LxSourcesEnabled:      false,
		LxSourceMode:          LxSourceModeAuto,
		LxSourceID:            "",
		LastfmEnabled:         false,
		ListenBrainzEnabled:   false,
	}
}

func (s Settings) ScanIntervalDuration() time.Duration {
	if s.ScanInterval == "" || s.ScanInterval == "0" {
		return 0
	}
	d, err := time.ParseDuration(s.ScanInterval)
	if err != nil || d < 0 {
		return 0
	}
	return d
}

func (s Settings) IgnoredArticleList() []string { return strings.Fields(s.IgnoredArticles) }

func (s Settings) ArtistSeparatorList() []string { return strings.Fields(s.ArtistSeparators) }

func (s Settings) ArtistSplitExceptionList() []string {
	var out []string
	for _, l := range strings.Split(s.ArtistSplitExceptions, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

func (s Settings) CoverArtPatterns() []string {
	var out []string
	for _, p := range strings.Split(s.CoverArtFiles, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func FormatDuration(d time.Duration) string {
	if d == 0 {
		return "0"
	}
	s := d.String()
	if strings.HasSuffix(s, "m0s") {
		s = s[:len(s)-2]
	}
	if strings.HasSuffix(s, "h0m") {
		s = s[:len(s)-2]
	}
	return s
}
