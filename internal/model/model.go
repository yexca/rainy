// Package model holds the shared data structures of Rainy. Each struct carries `db` tags
// (SQLite column names, see internal/db/migrations) and `json` tags; the JSON form is the
// native API shape mirrored in web/src/lib/api/types.ts.
//
// Fields documented as "computed" are not stored; the store fills them before returning
// (see the Fill methods and store's fill helpers). Slices always marshal as JSON arrays,
// never null.
//
// This package must not import other internal packages.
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

// Library is a music folder root.
type Library struct {
	ID         int64  `db:"id" json:"id"`
	Name       string `db:"name" json:"name"`
	Path       string `db:"path" json:"path"`       // absolute OS path
	Program    bool   `db:"program" json:"program"` // every track is a program episode (Track.Program)
	CreatedAt  int64  `db:"created_at" json:"createdAt"`
	UpdatedAt  int64  `db:"updated_at" json:"updatedAt"`
	LastScanAt int64  `db:"last_scan_at" json:"lastScanAt"`
	RemovedAt  int64  `db:"removed_at" json:"removedAt"` // unix ms the library was removed, 0 = active
}

// Removed reports whether the library was removed (kept until an administrator purges it).
func (l *Library) Removed() bool { return l.RemovedAt != 0 }

// User is an account. PasswordEnc is the reversibly encrypted password (needed for
// Subsonic token auth) and is never serialised.
type User struct {
	ID          string `db:"id" json:"id"`
	Username    string `db:"username" json:"username"`
	DisplayName string `db:"display_name" json:"displayName"`
	Email       string `db:"email" json:"email"`
	PasswordEnc string `db:"password_enc" json:"-"`
	IsAdmin     bool   `db:"is_admin" json:"isAdmin"`
	CanManage   bool   `db:"can_manage" json:"canManage"`
	CanDownload bool   `db:"can_download" json:"canDownload"`
	// RestrictLibraries limits the user to LibraryIDs and LibraryFolders; otherwise every
	// library is readable, including ones added later. Administrators and managers always
	// read every library.
	RestrictLibraries bool            `db:"restrict_libraries" json:"restrictLibraries"`
	LibraryIDs        []int64         `db:"-" json:"libraryIds"`     // granted libraries when restricted, else empty
	LibraryFolders    []LibraryFolder `db:"-" json:"libraryFolders"` // granted folders when restricted, else empty
	APIKeyHash        *string         `db:"api_key_hash" json:"-"`
	HasAPIKey         bool            `db:"-" json:"hasApiKey"` // computed
	// TOTPSecretEnc is the encrypted two-factor secret ("" = two-factor sign-in off);
	// TOTPLastStep the time step of the last accepted code, so each code works once.
	TOTPSecretEnc string `db:"totp_secret_enc" json:"-"`
	TOTPLastStep  int64  `db:"totp_last_step" json:"-"`
	// AppPasswordEnc is the encrypted app password Subsonic clients sign in with while
	// two-factor sign-in is on ("" = none).
	AppPasswordEnc string `db:"app_password_enc" json:"-"`
	TwoFactor      bool   `db:"-" json:"twoFactor"`      // computed: two-factor sign-in is on
	HasAppPassword bool   `db:"-" json:"hasAppPassword"` // computed
	CreatedAt      int64  `db:"created_at" json:"createdAt"`
	UpdatedAt      int64  `db:"updated_at" json:"updatedAt"`
	LastLoginAt    int64  `db:"last_login_at" json:"lastLoginAt"`
	LastSeenAt     int64  `db:"last_seen_at" json:"lastSeenAt"`
}

// LibraryFolder is a folder of a library granted to a restricted user: the tracks in it and
// in every folder below it are readable. Path is library-relative with "/" and never "".
type LibraryFolder struct {
	LibraryID int64  `db:"library_id" json:"libraryId"`
	Path      string `db:"path" json:"path"`
}

// CanEdit reports whether the user may modify library files (tags, covers, rename, …).
func (u *User) CanEdit() bool { return u != nil && (u.IsAdmin || u.CanManage) }

// HasDownloadRole reports whether the user's roles allow downloading: CanDownload, which
// administrators always have.
func (u *User) HasDownloadRole() bool { return u != nil && (u.IsAdmin || u.CanDownload) }

// MayDownload reports whether the user may download under settings s: the download role
// while s.EnableDownloads, which applies to everyone, is on. It is the one download rule
// of both APIs and of the web app's download actions; pass the settings App.Settings
// returns, which turn downloads off in demo mode.
func (u *User) MayDownload(s Settings) bool { return u.HasDownloadRole() && s.EnableDownloads }

// RestrictedLibraries returns the whole libraries and the folders the user may read and
// true, or nil, nil and false when the user reads every library (administrators, managers
// and unrestricted users).
func (u *User) RestrictedLibraries() ([]int64, []LibraryFolder, bool) {
	if u == nil || u.CanEdit() || !u.RestrictLibraries {
		return nil, nil, false
	}
	return u.LibraryIDs, u.LibraryFolders, true
}

// ReadableLibraries returns the sorted ids of the libraries the user's grants reach at
// least in part: its whole libraries and the libraries of its folders.
func (u *User) ReadableLibraries() []int64 {
	ids := slices.Clone(u.LibraryIDs)
	for _, f := range u.LibraryFolders {
		ids = append(ids, f.LibraryID)
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// NormalizeLibraries makes the stored access match the effective one: administrators and
// managers are never restricted, and only a restricted user keeps grants. Library ids end
// up sorted and distinct. Folders are cleaned with CleanFolderPath (an invalid one is kept
// for the store to reject), sorted, made distinct, and dropped when a granted library or
// another granted folder already contains them.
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
		// A folder sorts before what it contains, but siblings such as "a b" may sort in
		// between ("a" < "a b" < "a/x"), so compare with every kept folder.
		if slices.ContainsFunc(kept, func(k LibraryFolder) bool { return k.Contains(f.LibraryID, f.Path) }) {
			continue
		}
		kept = append(kept, f)
	}
	u.LibraryFolders = kept
}

// Contains reports whether the library-relative dir of library libraryID is f or lies
// below it.
func (f LibraryFolder) Contains(libraryID int64, dir string) bool {
	return f.LibraryID == libraryID && (dir == f.Path || strings.HasPrefix(dir, f.Path+"/"))
}

// maxFolderPath bounds a granted folder path (bytes).
const maxFolderPath = 1024

// CleanFolderPath returns the library-relative folder p with "/" separators and without
// surrounding spaces or slashes, and whether it is a valid granted folder: not the library
// root, at most maxFolderPath bytes, and without empty, "." or ".." segments or control
// characters.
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

// Fill computes derived fields.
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

// Track is one audio file.
type Track struct {
	ID            string   `db:"id" json:"id"`
	LibraryID     int64    `db:"library_id" json:"libraryId"`
	Path          string   `db:"path" json:"path"` // library-relative, forward slashes
	Dir           string   `db:"dir" json:"dir"`   // library-relative parent dir, "" for root
	Filename      string   `db:"filename" json:"filename"`
	Suffix        string   `db:"suffix" json:"suffix"` // lower-case extension without dot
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
	OriginalYear  int      `db:"original_year" json:"originalYear"`
	Genre         string   `db:"genre" json:"genre"` // genres joined with "; "
	Genres        []string `db:"-" json:"genres"`    // computed from Genre
	Composer      string   `db:"composer" json:"composer"`
	Comment       string   `db:"comment" json:"comment"`
	Lyrics        string   `db:"lyrics" json:"-"` // embedded lyrics; only loaded by store.GetTrack
	HasLrc        bool     `db:"has_lrc" json:"hasLrc"`
	BPM           int      `db:"bpm" json:"bpm"`
	Compilation   bool     `db:"compilation" json:"compilation"`
	Duration      float64  `db:"duration" json:"duration"` // seconds
	Bitrate       int      `db:"bitrate" json:"bitrate"`   // kbit/s
	SampleRate    int      `db:"sample_rate" json:"sampleRate"`
	BitDepth      int      `db:"bit_depth" json:"bitDepth"`
	Channels      int      `db:"channels" json:"channels"`
	Codec         string   `db:"codec" json:"codec"`
	HasCover      bool     `db:"has_cover" json:"hasCover"` // embedded picture present
	// CoverHash identifies the embedded picture (tags.Metadata.PictureHash); tracks with the
	// same one share a cover-art id (store fillTrack).
	CoverHash string `db:"cover_hash" json:"-"`

	RGTrackGain *float64 `db:"rg_track_gain" json:"rgTrackGain"`
	RGTrackPeak *float64 `db:"rg_track_peak" json:"rgTrackPeak"`
	RGAlbumGain *float64 `db:"rg_album_gain" json:"rgAlbumGain"`
	RGAlbumPeak *float64 `db:"rg_album_peak" json:"rgAlbumPeak"`
	// MeasuredGain and MeasuredPeak are the stored Loudness of the indexed file version (nil when
	// not measured); selected by the store, never written with the track.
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
	SearchReadings   string `db:"search_readings" json:"-"` // util.Readings of the names in SearchText
	Missing          bool   `db:"missing" json:"missing"`
	CreatedAt        int64  `db:"created_at" json:"createdAt"`
	UpdatedAt        int64  `db:"updated_at" json:"updatedAt"`

	// AlbumArtistTag is the raw ALBUMARTIST tag ("" when absent); AlbumArtist is the effective
	// album artist after the fallbacks and album grouping.
	AlbumArtistTag string `db:"album_artist_tag" json:"-"`

	// Artists and AlbumArtists are every artist of the track and of its effective album
	// artist, in tag order (the track_artists rows); Artist and AlbumArtist are their joined
	// display strings and ArtistID / AlbumArtistID the ids of the first ones. The store fills
	// them from ArtistLinks, its encoded form, and writes them on UpsertTracks (empty: one
	// artist from Artist / AlbumArtist).
	Artists      []ArtistRef `db:"-" json:"artists"`
	AlbumArtists []ArtistRef `db:"-" json:"albumArtists"`
	ArtistLinks  string      `db:"artist_links" json:"-"`

	// Per-user annotation (zero values when queried without a user).
	StarredAt *int64 `db:"starred_at" json:"starredAt"`
	Rating    int    `db:"rating" json:"rating"`
	PlayCount int    `db:"play_count" json:"playCount"`
	PlayedAt  int64  `db:"played_at" json:"playedAt"`

	// Query helpers (selected by the store, never serialised).
	HasEmbeddedLyrics bool  `db:"has_embedded_lyrics" json:"-"` // (lyrics != '') in list queries
	AlbumUpdatedAt    int64 `db:"album_updated_at" json:"-"`    // albums.updated_at, for CoverArt
	// CoverRef is the smallest id of the live, readable tracks with the same CoverHash, for
	// CoverArt ("" without a shareable hash).
	CoverRef string `db:"cover_ref" json:"-"`

	// Program is computed by the store, never stored: the track lies in a program folder.
	Program bool `db:"program" json:"program"`

	// SegmentCount is the number of songs its sidecar .cue sheet marks inside the file
	// (ListSegments); SegmentsSig identifies the indexed sheet for the scanner.
	SegmentCount int    `db:"segment_count" json:"segmentCount"`
	SegmentsSig  string `db:"segments_sig" json:"-"`

	// Computed.
	Starred     bool   `db:"-" json:"starred"`
	CoverArt    string `db:"-" json:"coverArt"`
	ContentType string `db:"-" json:"contentType"`
	HasLyrics   bool   `db:"-" json:"hasLyrics"`
}

// Fill computes the derived fields that do not depend on other packages (Genres, Starred,
// HasLyrics). CoverArt and ContentType are set by the store.
func (t *Track) Fill() {
	t.Genres = SplitGenre(t.Genre)
	t.Starred = t.StarredAt != nil
	t.HasLyrics = t.Lyrics != "" || t.HasEmbeddedLyrics || t.HasLrc
	if t.Lyrics != "" {
		t.HasEmbeddedLyrics = true
	}
}

// MarshalJSON guarantees `genres` is an array even for tracks that were never filled.
//
// Because of this method, do NOT embed Track in another struct that is marshalled to
// JSON: the promoted MarshalJSON would silently drop the outer struct's fields. Use a
// named field instead (e.g. a field "Track model.Track" tagged json:"track"). The same
// applies to EditLogEntry.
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

// ArtistRef names one artist of a track or album.
type ArtistRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// SingleArtist is the artist list of a row with one artist, empty when it has none. It never
// returns nil.
func SingleArtist(id, name string) []ArtistRef {
	if id == "" && name == "" {
		return []ArtistRef{}
	}
	return []ArtistRef{{ID: id, Name: name}}
}

// ArtistNames returns the names of refs.
func ArtistNames(refs []ArtistRef) []string {
	out := make([]string, len(refs))
	for i, r := range refs {
		out[i] = r.Name
	}
	return out
}

// GenreJoiner joins multiple genres in Track.Genre.
const GenreJoiner = "; "

// SplitGenre splits a stored Track.Genre value ("Pop; Rock") into its parts. It never
// returns nil.
func SplitGenre(s string) []string {
	out := []string{}
	for _, g := range strings.Split(s, ";") {
		if g = strings.TrimSpace(g); g != "" {
			out = append(out, g)
		}
	}
	return out
}

// Album is an aggregate over tracks sharing album_id.
type Album struct {
	ID             string  `db:"id" json:"id"`
	LibraryID      int64   `db:"library_id" json:"libraryId"`
	Name           string  `db:"name" json:"name"`
	SortName       string  `db:"sort_name" json:"sortName"`
	AlbumArtist    string  `db:"album_artist" json:"artist"`
	AlbumArtistID  string  `db:"album_artist_id" json:"artistId"`
	Year           int     `db:"year" json:"year"`
	ReleaseDate    string  `db:"release_date" json:"releaseDate"` // "YYYY-MM" or "YYYY-MM-DD" in Year, or ""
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

	// Program is computed by the store, never stored: the album has present tracks and
	// every one of them lies in a program folder.
	Program bool `db:"program" json:"program"`

	// Artists are the album artists of its present tracks (AlbumArtistID first, then in tag
	// order), filled by the store from ArtistLinks; AlbumArtist is the display string.
	Artists     []ArtistRef `db:"-" json:"artists"`
	ArtistLinks string      `db:"artist_links" json:"-"`

	Starred  bool   `db:"-" json:"starred"`  // computed
	CoverArt string `db:"-" json:"coverArt"` // computed
}

// DiscArt is the picture of one disc's printed face (album_discs), found next to the album's
// tracks by scans.
type DiscArt struct {
	Disc int    `db:"disc" json:"disc"` // tracks without a disc number are disc 1
	Path string `db:"path" json:"-"`    // absolute path of the image
	// CoverArt is its cover-art id (util.DiscCoverArtID), set by the API.
	CoverArt string `db:"-" json:"coverArt"`
}

// Fill computes Starred and, when the store left it empty, Artists (CoverArt is set by the
// store).
func (a *Album) Fill() {
	a.Starred = a.StarredAt != nil
	if len(a.Artists) == 0 {
		a.Artists = SingleArtist(a.AlbumArtistID, a.AlbumArtist)
	}
}

// Artist is an aggregate over the tracks linked to it as artist or album artist
// (track_artists).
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

	Starred  bool   `db:"-" json:"starred"`  // computed
	CoverArt string `db:"-" json:"coverArt"` // computed
}

// Fill computes Starred (CoverArt is set by the store).
func (a *Artist) Fill() { a.Starred = a.StarredAt != nil }

// ArtistMember is a member of a group, or a group of a member (artist_members). HasPage is
// false when the artist has no song the user can see; only ID and Name are set then.
type ArtistMember struct {
	Artist
	HasPage bool `json:"hasPage"`
}

// ArtistGroup is a group with a member list (artist_members) and its members in list order.
type ArtistGroup struct {
	ArtistMember
	Members []ArtistMember `json:"members"`
}

// ArtistAliases is the names of an artist with aliases (artist_aliases): the name its id comes
// from, the other names merged into it in list order, and the name it is shown with (one of
// them).
type ArtistAliases struct {
	Name    string   `json:"name"`
	Aliases []string `json:"aliases"`
	Display string   `json:"display"`
}

// MergedArtist is an artist with aliases and its names.
type MergedArtist struct {
	ArtistMember
	Names ArtistAliases `json:"names"`
}

// ArtistLetter is one index letter of an artist list sorted by name: how many artists it
// holds and the list offset of its first one.
type ArtistLetter struct {
	Key    string `db:"key" json:"key"` // "#" or "A".."Z" (Artist.IndexKey)
	Count  int    `db:"count" json:"count"`
	Offset int    `db:"-" json:"offset"`
}

// Genre with counts over non-missing tracks.
type Genre struct {
	ID         string `db:"id" json:"id"`
	Name       string `db:"name" json:"name"`
	SongCount  int    `db:"song_count" json:"songCount"`
	AlbumCount int    `db:"album_count" json:"albumCount"`
}

// Playlist metadata. SongCount/Duration count only non-missing tracks.
type Playlist struct {
	ID        string  `db:"id" json:"id"`
	Name      string  `db:"name" json:"name"`
	Comment   string  `db:"comment" json:"comment"`
	OwnerID   string  `db:"owner_id" json:"ownerId"`
	OwnerName string  `db:"owner_name" json:"ownerName"` // joined users.username
	Public    bool    `db:"public" json:"public"`
	SongCount int     `db:"song_count" json:"songCount"`
	Duration  float64 `db:"duration" json:"duration"`
	CreatedAt int64   `db:"created_at" json:"createdAt"`
	UpdatedAt int64   `db:"updated_at" json:"updatedAt"`
	CoverArt  string  `db:"-" json:"coverArt"` // computed "pl-<id>_<v>"
	// AlbumsUpdatedAt is the latest updated_at of the albums of its (non-missing) tracks;
	// it versions CoverArt together with UpdatedAt (the mosaic shows album covers).
	AlbumsUpdatedAt int64 `db:"albums_updated_at" json:"-"`
}

// PlayQueue is a user's saved play queue (shared between the web UI and Subsonic clients).
// store.GetPlayQueue always returns a non-nil TrackIDs. It deliberately has no MarshalJSON
// so it can be embedded in response structs (GET /api/queue adds `tracks`).
type PlayQueue struct {
	TrackIDs   []string `json:"trackIds"`
	CurrentID  string   `json:"currentId"`
	PositionMs int64    `json:"positionMs"`
	ChangedBy  string   `json:"changedBy"`
	UpdatedAt  int64    `json:"updatedAt"`
	// Segments holds the segment position played by each entry of TrackIDs (0 = the whole
	// track). The store always returns one per track id; a missing or mismatched list is
	// saved as zeros.
	Segments []int `json:"segments"`
	// CurrentIndex is the position of the current entry in TrackIDs (a queue may hold the
	// same song twice). The store normalizes it: when it does not point at CurrentID it
	// becomes the first occurrence of CurrentID (-1 when absent).
	CurrentIndex int `json:"-"`
}

// Loudness is how loud a track's file was measured, in the terms of ReplayGain tags: Gain (dB)
// brings it to -18 LUFS (0 for silence), and Peak is its true peak (1 = full scale).
type Loudness struct {
	Gain  float64   `db:"gain" json:"gain"`
	Peak  float64   `db:"peak" json:"peak"`
	Sound SoundSpan `db:"sound" json:"sound,omitzero"` // zero when only the loudness is known
}

// SoundSpan is where the sound of a file lies, in seconds from its start: silence ends at Start,
// the file is near its opening level from Rise and near its closing level until Fall, and only
// silence follows End. Rise is well after Start in a file that fades in, and Fall well before
// End in one that fades out. In a silent file all four are its duration.
type SoundSpan struct {
	Start float64 `db:"start" json:"start"`
	Rise  float64 `db:"rise" json:"rise"`
	Fall  float64 `db:"fall" json:"fall"`
	End   float64 `db:"end" json:"end"`
}

// Segment is one song inside a track's file (a track of its sidecar .cue sheet). Position is
// 1-based in time order; StartMs < EndMs ≤ the file's duration.
type Segment struct {
	Position int    `db:"position" json:"position"`
	StartMs  int64  `db:"start_ms" json:"startMs"`
	EndMs    int64  `db:"end_ms" json:"endMs"`
	Title    string `db:"title" json:"title"`
	Artist   string `db:"artist" json:"artist"`
}

// CurrentPos returns the index of the current entry in TrackIDs (normalized
// CurrentIndex), or -1.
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

// ProgramFolder marks a library folder as holding program episodes: every track in it and
// in every folder below it is a program (Track.Program). Path is library-relative with "/"
// and never "".
type ProgramFolder struct {
	LibraryID int64  `db:"library_id" json:"libraryId"`
	Path      string `db:"path" json:"path"`
	CreatedAt int64  `db:"created_at" json:"createdAt"`
}

// Bookmark is a saved playback position within a track.
type Bookmark struct {
	TrackID    string `db:"track_id" json:"trackId"`
	PositionMs int64  `db:"position_ms" json:"positionMs"`
	Comment    string `db:"comment" json:"comment"`
	CreatedAt  int64  `db:"created_at" json:"createdAt"`
	UpdatedAt  int64  `db:"updated_at" json:"updatedAt"`
}

// RadioStation is an internet radio stream.
type RadioStation struct {
	ID          string `db:"id" json:"id"`
	Name        string `db:"name" json:"name"`
	StreamURL   string `db:"stream_url" json:"streamUrl"`
	HomepageURL string `db:"homepage_url" json:"homepageUrl"`
	CreatedAt   int64  `db:"created_at" json:"createdAt"`
	UpdatedAt   int64  `db:"updated_at" json:"updatedAt"`
}

// EditLogEntry records a library modification.
type EditLogEntry struct {
	ID        int64           `db:"id" json:"id"`
	UserID    string          `db:"user_id" json:"userId"`
	Username  string          `db:"username" json:"username"`
	Action    string          `db:"action" json:"action"` // tags|cover|lyrics|rename|delete|restore|upload|purge|encoding
	TrackID   string          `db:"track_id" json:"trackId"`
	Path      string          `db:"path" json:"path"`
	Details   json.RawMessage `db:"details" json:"details"`
	CreatedAt int64           `db:"created_at" json:"createdAt"`
}

// MarshalJSON guarantees `details` is a JSON value (defaults to {}). Do not embed
// EditLogEntry in another JSON struct (see Track.MarshalJSON).
func (e EditLogEntry) MarshalJSON() ([]byte, error) {
	type plain EditLogEntry
	p := plain(e)
	if len(p.Details) == 0 || !json.Valid(p.Details) {
		p.Details = json.RawMessage("{}")
	}
	return json.Marshal(p)
}

// TrashEntry is a deleted file kept under <data>/trash.
type TrashEntry struct {
	ID           string `db:"id" json:"id"`
	LibraryID    int64  `db:"library_id" json:"libraryId"`
	OriginalPath string `db:"original_path" json:"originalPath"` // library-relative
	TrashPath    string `db:"trash_path" json:"trashPath"`       // relative to <data>/trash
	Size         int64  `db:"size" json:"size"`
	Title        string `db:"title" json:"title"`
	Artist       string `db:"artist" json:"artist"`
	Album        string `db:"album" json:"album"`
	TrackID      string `db:"track_id" json:"trackId"`
	DeletedBy    string `db:"deleted_by" json:"deletedBy"`
	DeletedAt    int64  `db:"deleted_at" json:"deletedAt"`
}

// Session is a web login session; the plain token is only known to the client.
type Session struct {
	TokenHash  string `db:"token_hash" json:"-"`
	UserID     string `db:"user_id" json:"userId"`
	UserAgent  string `db:"user_agent" json:"userAgent"`
	IP         string `db:"ip" json:"ip"`
	CreatedAt  int64  `db:"created_at" json:"createdAt"`
	LastSeenAt int64  `db:"last_seen_at" json:"lastSeenAt"`
	ExpiresAt  int64  `db:"expires_at" json:"expiresAt"`
}

// Settings are the runtime-editable server settings (stored in the settings table as JSON
// values merged over DefaultSettings).
type Settings struct {
	ScanInterval          string `json:"scanInterval"`          // Go duration, "0" = disabled
	ScanOnStart           bool   `json:"scanOnStart"`           // quick scan of every library when the server starts
	GenreSeparators       string `json:"genreSeparators"`       // runes that split multi-genre tags
	ArtistSeparators      string `json:"artistSeparators"`      // space separated texts that split one ARTIST / ALBUMARTIST value (DefaultArtistSeparators; "" = only real multi-value tags)
	ArtistSplitExceptions string `json:"artistSplitExceptions"` // newline separated artist names, such as groups, that ArtistSeparators never split
	IgnoredArticles       string `json:"ignoredArticles"`       // space separated
	CoverArtFiles         string `json:"coverArtFiles"`         // comma separated glob patterns, by priority
	LyricsPriority        string `json:"lyricsPriority"`        // "lrc" (sidecar .lrc first) | "embedded" (embedded tag first)
	TranscodeFormat       string `json:"transcodeFormat"`       // mp3|opus|aac
	TranscodeBitrate      int    `json:"transcodeBitrate"`      // kbps
	RenamePattern         string `json:"renamePattern"`         // see docs/architecture/contract.md §7.6
	OrganizeByTags        bool   `json:"organizeByTags"`        // place uploads and downloads by RenamePattern unless the request says otherwise
	ReviewDownloads       bool   `json:"reviewDownloads"`       // hold link and online downloads for review before importing them unless the request says otherwise
	FixEncodingOnScan     bool   `json:"fixEncodingOnScan"`     // repair GBK/Big5/SJIS mojibake when reading
	EnableDownloads       bool   `json:"enableDownloads"`
	OnlineMetadata        bool   `json:"onlineMetadata"`        // allow managers to search online catalogues (outbound requests)
	OnlineMetadataChinaIP bool   `json:"onlineMetadataChinaIp"` // send a mainland-China X-Real-IP to the Chinese catalogues
	YtdlpEnabled          bool   `json:"ytdlpEnabled"`          // allow managers to download audio from YouTube / bilibili / SoundCloud with yt-dlp (outbound requests)
	YtdlpBilibiliRefresh  bool   `json:"ytdlpBilibiliRefresh"`  // renew the bilibili QR sign-in in the background while ytdlpEnabled is on (outbound requests)
	LxSourcesEnabled      bool   `json:"lxSourcesEnabled"`      // allow lx-music source scripts and online music downloads (outbound requests)
	LxSourceMode          string `json:"lxSourceMode"`          // "auto" (try enabled sources by priority) | "fixed" (only LxSourceID)
	LxSourceID            string `json:"lxSourceId"`            // the source used in "fixed" mode
	LastfmEnabled         bool   `json:"lastfmEnabled"`         // allow users to scrobble to Last.fm (outbound requests; needs an API key)
	ListenBrainzEnabled   bool   `json:"listenBrainzEnabled"`   // allow users to scrobble to ListenBrainz (outbound requests)
}

// Values of Settings.LyricsPriority.
const (
	LyricsPriorityLRC      = "lrc"
	LyricsPriorityEmbedded = "embedded"
)

// Values of Settings.LxSourceMode.
const (
	LxSourceModeAuto  = "auto"
	LxSourceModeFixed = "fixed"
)

// LxSource is an imported lx-music custom source script (table lx_sources). The native API
// shape is lxmusic.SourceInfo; the script itself is never returned.
type LxSource struct {
	ID               string `db:"id"`
	Name             string `db:"name"`
	Description      string `db:"description"`
	Version          string `db:"version"`
	Author           string `db:"author"`
	Homepage         string `db:"homepage"`
	SourceURL        string `db:"source_url"`
	Script           string `db:"script"` // empty in list queries
	ScriptHash       string `db:"script_hash"`
	ScriptSize       int    `db:"script_size"` // computed: length of script in bytes
	Enabled          bool   `db:"enabled"`
	Position         int    `db:"position"`
	AllowUpdateAlert bool   `db:"allow_update_alert"`
	Platforms        string `db:"platforms"` // JSON object platform → qualities
	LastError        string `db:"last_error"`
	LoadedAt         int64  `db:"loaded_at"`
	UpdateLog        string `db:"update_log"`
	UpdateURL        string `db:"update_url"`
	UpdateAt         int64  `db:"update_at"`
	CreatedAt        int64  `db:"created_at"`
	UpdatedAt        int64  `db:"updated_at"`
}

// Origins of a play (play_history.origin): how the song got into the web player's queue. Only
// the recommendations read them. Songs the user queued themselves are PlayOriginUser, every
// other known origin is something Rainy suggested.
const (
	PlayOriginUnknown = ""      // recorded before origins, by a Subsonic client, or not reported
	PlayOriginUser    = "user"  // the user played or queued it
	PlayOriginAuto    = "auto"  // infinite mode or "Play similar songs" added it
	PlayOriginMix     = "mix"   // the daily or weekly mix
	PlayOriginPicks   = "picks" // the song picks of the home page
)

// PlayOrigin returns the origin a client reported, PlayOriginUnknown for one this version
// does not know.
func PlayOrigin(reported string) string {
	switch reported {
	case PlayOriginUser, PlayOriginAuto, PlayOriginMix, PlayOriginPicks:
		return reported
	}
	return PlayOriginUnknown
}

// Play is one entry of a user's listening history (table play_history). Title, Artist,
// Album, AlbumArtist, ArtistID, AlbumID and Duration come from the live track row when it
// still exists and from the snapshot taken at play time otherwise.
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
	// Track is the live track (with the user's annotations), nil when it was purged or is
	// missing; the web app then shows the entry without play or link actions.
	Track *Track `db:"-" json:"track"`
}

// Scrobbling services (scrobble_accounts.service).
const (
	ScrobbleLastfm       = "lastfm"
	ScrobbleListenBrainz = "listenbrainz"
)

// ScrobbleAccount is a user's linked scrobbling account (table scrobble_accounts). The API
// shape is scrobble.AccountStatus; the credential is never returned.
type ScrobbleAccount struct {
	UserID        string `db:"user_id"`
	Service       string `db:"service"`
	Username      string `db:"username"`
	CredentialEnc string `db:"credential_enc"` // encrypted session key / user token; "" = revoked
	Enabled       bool   `db:"enabled"`
	LastError     string `db:"last_error"`
	LastErrorAt   int64  `db:"last_error_at"`
	LastSentAt    int64  `db:"last_sent_at"`
	CreatedAt     int64  `db:"created_at"`
	UpdatedAt     int64  `db:"updated_at"`
}

// QueuedScrobble is a play waiting to be sent to a scrobbling service (table
// scrobble_queue): a snapshot of the track at play time.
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

// DefaultArtistSeparators is the default Settings.ArtistSeparators. Migration
// 0021_default_artist_separators stores the same text where the earlier empty default is
// stored; keep the two equal.
const DefaultArtistSeparators = "/ 、 ; ； & feat. ft."

// DefaultSettings returns the settings used when nothing is stored. scanInterval is the
// RAINY_SCAN_INTERVAL value.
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

// ScanIntervalDuration parses ScanInterval ("0"/"" or invalid → 0 = disabled).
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

// IgnoredArticleList splits IgnoredArticles on whitespace.
func (s Settings) IgnoredArticleList() []string { return strings.Fields(s.IgnoredArticles) }

// ArtistSeparatorList splits ArtistSeparators on whitespace.
func (s Settings) ArtistSeparatorList() []string { return strings.Fields(s.ArtistSeparators) }

// ArtistSplitExceptionList splits ArtistSplitExceptions into its trimmed, non-empty lines.
func (s Settings) ArtistSplitExceptionList() []string {
	var out []string
	for _, l := range strings.Split(s.ArtistSplitExceptions, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// CoverArtPatterns splits CoverArtFiles on commas (trimmed, empty entries dropped).
func (s Settings) CoverArtPatterns() []string {
	var out []string
	for _, p := range strings.Split(s.CoverArtFiles, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// FormatDuration renders d compactly: 0 → "0", 1h → "1h", 90m → "1h30m", 45s → "45s".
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
