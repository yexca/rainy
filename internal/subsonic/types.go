package subsonic

import "encoding/xml"

const (
	apiVersion   = "1.16.1"
	serverType   = "rainy"
	xmlNamespace = "http://subsonic.org/restapi"
)

type Response struct {
	XMLName       xml.Name `xml:"subsonic-response" json:"-"`
	Xmlns         string   `xml:"xmlns,attr" json:"-"`
	Status        string   `xml:"status,attr" json:"status"`
	Version       string   `xml:"version,attr" json:"version"`
	Type          string   `xml:"type,attr" json:"type"`
	ServerVersion string   `xml:"serverVersion,attr" json:"serverVersion"`
	OpenSubsonic  bool     `xml:"openSubsonic,attr" json:"openSubsonic"`

	Error *Error `xml:"error,omitempty" json:"error,omitempty"`

	License                *License               `xml:"license,omitempty" json:"license,omitempty"`
	OpenSubsonicExtensions []Extension            `xml:"openSubsonicExtensions,omitempty" json:"openSubsonicExtensions,omitempty"`
	TokenInfo              *TokenInfo             `xml:"tokenInfo,omitempty" json:"tokenInfo,omitempty"`
	MusicFolders           *MusicFolders          `xml:"musicFolders,omitempty" json:"musicFolders,omitempty"`
	Indexes                *Indexes               `xml:"indexes,omitempty" json:"indexes,omitempty"`
	Directory              *Directory             `xml:"directory,omitempty" json:"directory,omitempty"`
	Genres                 *Genres                `xml:"genres,omitempty" json:"genres,omitempty"`
	Artists                *ArtistsID3            `xml:"artists,omitempty" json:"artists,omitempty"`
	Artist                 *ArtistWithAlbumsID3   `xml:"artist,omitempty" json:"artist,omitempty"`
	Album                  *AlbumWithSongsID3     `xml:"album,omitempty" json:"album,omitempty"`
	Song                   *Child                 `xml:"song,omitempty" json:"song,omitempty"`
	ArtistInfo             *ArtistInfo            `xml:"artistInfo,omitempty" json:"artistInfo,omitempty"`
	ArtistInfo2            *ArtistInfo2           `xml:"artistInfo2,omitempty" json:"artistInfo2,omitempty"`
	AlbumInfo              *AlbumInfo             `xml:"albumInfo,omitempty" json:"albumInfo,omitempty"`
	SimilarSongs           *Songs                 `xml:"similarSongs,omitempty" json:"similarSongs,omitempty"`
	SimilarSongs2          *Songs                 `xml:"similarSongs2,omitempty" json:"similarSongs2,omitempty"`
	TopSongs               *Songs                 `xml:"topSongs,omitempty" json:"topSongs,omitempty"`
	AlbumList              *AlbumList             `xml:"albumList,omitempty" json:"albumList,omitempty"`
	AlbumList2             *AlbumList2            `xml:"albumList2,omitempty" json:"albumList2,omitempty"`
	RandomSongs            *Songs                 `xml:"randomSongs,omitempty" json:"randomSongs,omitempty"`
	SongsByGenre           *Songs                 `xml:"songsByGenre,omitempty" json:"songsByGenre,omitempty"`
	NowPlaying             *NowPlaying            `xml:"nowPlaying,omitempty" json:"nowPlaying,omitempty"`
	Starred                *Starred               `xml:"starred,omitempty" json:"starred,omitempty"`
	Starred2               *Starred2              `xml:"starred2,omitempty" json:"starred2,omitempty"`
	SearchResult           *SearchResult          `xml:"searchResult,omitempty" json:"searchResult,omitempty"`
	SearchResult2          *SearchResult2         `xml:"searchResult2,omitempty" json:"searchResult2,omitempty"`
	SearchResult3          *SearchResult3         `xml:"searchResult3,omitempty" json:"searchResult3,omitempty"`
	Playlists              *Playlists             `xml:"playlists,omitempty" json:"playlists,omitempty"`
	Playlist               *PlaylistWithSongs     `xml:"playlist,omitempty" json:"playlist,omitempty"`
	Lyrics                 *Lyrics                `xml:"lyrics,omitempty" json:"lyrics,omitempty"`
	LyricsList             *LyricsList            `xml:"lyricsList,omitempty" json:"lyricsList,omitempty"`
	Bookmarks              *Bookmarks             `xml:"bookmarks,omitempty" json:"bookmarks,omitempty"`
	PlayQueue              *PlayQueue             `xml:"playQueue,omitempty" json:"playQueue,omitempty"`
	PlayQueueByIndex       *PlayQueueByIndex      `xml:"playQueueByIndex,omitempty" json:"playQueueByIndex,omitempty"`
	User                   *User                  `xml:"user,omitempty" json:"user,omitempty"`
	Users                  *Users                 `xml:"users,omitempty" json:"users,omitempty"`
	ScanStatus             *ScanStatus            `xml:"scanStatus,omitempty" json:"scanStatus,omitempty"`
	InternetRadioStations  *InternetRadioStations `xml:"internetRadioStations,omitempty" json:"internetRadioStations,omitempty"`
	Podcasts               *Podcasts              `xml:"podcasts,omitempty" json:"podcasts,omitempty"`
	NewestPodcasts         *NewestPodcasts        `xml:"newestPodcasts,omitempty" json:"newestPodcasts,omitempty"`
	Shares                 *Shares                `xml:"shares,omitempty" json:"shares,omitempty"`
	ChatMessages           *ChatMessages          `xml:"chatMessages,omitempty" json:"chatMessages,omitempty"`
	Videos                 *Videos                `xml:"videos,omitempty" json:"videos,omitempty"`
}

type Error struct {
	Code    int    `xml:"code,attr" json:"code"`
	Message string `xml:"message,attr,omitempty" json:"message,omitempty"`
}

type License struct {
	Valid bool `xml:"valid,attr" json:"valid"`
}

type Extension struct {
	Name     string `xml:"name,attr" json:"name"`
	Versions []int  `xml:"versions" json:"versions"`
}

type TokenInfo struct {
	Username string `xml:"username,attr" json:"username"`
}

type MusicFolders struct {
	Folders []MusicFolder `xml:"musicFolder" json:"musicFolder"`
}

type MusicFolder struct {
	ID   int64  `xml:"id,attr" json:"id"`
	Name string `xml:"name,attr" json:"name"`
}

type Indexes struct {
	LastModified    int64    `xml:"lastModified,attr" json:"lastModified"`
	IgnoredArticles string   `xml:"ignoredArticles,attr" json:"ignoredArticles"`
	Index           []Index  `xml:"index" json:"index"`
	Child           []Child  `xml:"child" json:"child,omitempty"`
	Shortcut        []Artist `xml:"shortcut" json:"shortcut,omitempty"`
}

type Index struct {
	Name    string   `xml:"name,attr" json:"name"`
	Artists []Artist `xml:"artist" json:"artist"`
}

type Artist struct {
	ID         string `xml:"id,attr" json:"id"`
	Name       string `xml:"name,attr" json:"name"`
	CoverArt   string `xml:"coverArt,attr,omitempty" json:"coverArt,omitempty"`
	Starred    string `xml:"starred,attr,omitempty" json:"starred,omitempty"`
	UserRating int    `xml:"userRating,attr,omitempty" json:"userRating,omitempty"`
}

type Directory struct {
	ID         string  `xml:"id,attr" json:"id"`
	Parent     string  `xml:"parent,attr,omitempty" json:"parent,omitempty"`
	Name       string  `xml:"name,attr" json:"name"`
	Starred    string  `xml:"starred,attr,omitempty" json:"starred,omitempty"`
	UserRating int     `xml:"userRating,attr,omitempty" json:"userRating,omitempty"`
	PlayCount  int     `xml:"playCount,attr,omitempty" json:"playCount,omitempty"`
	Played     string  `xml:"played,attr,omitempty" json:"played,omitempty"`
	Children   []Child `xml:"child" json:"child"`
}

type Genres struct {
	Genres []Genre `xml:"genre" json:"genre"`
}

type Genre struct {
	Name       string `xml:",chardata" json:"value"`
	SongCount  int    `xml:"songCount,attr" json:"songCount"`
	AlbumCount int    `xml:"albumCount,attr" json:"albumCount"`
}

type ItemGenre struct {
	Name string `xml:"name,attr" json:"name"`
}

type ItemDate struct {
	Year  int `xml:"year,attr,omitempty" json:"year,omitempty"`
	Month int `xml:"month,attr,omitempty" json:"month,omitempty"`
	Day   int `xml:"day,attr,omitempty" json:"day,omitempty"`
}

type ArtistRef struct {
	ID   string `xml:"id,attr" json:"id"`
	Name string `xml:"name,attr" json:"name"`
}

type ReplayGain struct {
	TrackGain *float64 `xml:"trackGain,attr,omitempty" json:"trackGain,omitempty"`
	AlbumGain *float64 `xml:"albumGain,attr,omitempty" json:"albumGain,omitempty"`
	TrackPeak *float64 `xml:"trackPeak,attr,omitempty" json:"trackPeak,omitempty"`
	AlbumPeak *float64 `xml:"albumPeak,attr,omitempty" json:"albumPeak,omitempty"`
}

type Child struct {
	ID                    string      `xml:"id,attr" json:"id"`
	Parent                string      `xml:"parent,attr,omitempty" json:"parent,omitempty"`
	IsDir                 bool        `xml:"isDir,attr" json:"isDir"`
	Title                 string      `xml:"title,attr" json:"title"`
	Name                  string      `xml:"name,attr,omitempty" json:"name,omitempty"`
	Album                 string      `xml:"album,attr,omitempty" json:"album,omitempty"`
	Artist                string      `xml:"artist,attr,omitempty" json:"artist,omitempty"`
	Track                 int         `xml:"track,attr,omitempty" json:"track,omitempty"`
	Year                  int         `xml:"year,attr,omitempty" json:"year,omitempty"`
	Genre                 string      `xml:"genre,attr,omitempty" json:"genre,omitempty"`
	CoverArt              string      `xml:"coverArt,attr,omitempty" json:"coverArt,omitempty"`
	Size                  int64       `xml:"size,attr,omitempty" json:"size,omitempty"`
	ContentType           string      `xml:"contentType,attr,omitempty" json:"contentType,omitempty"`
	Suffix                string      `xml:"suffix,attr,omitempty" json:"suffix,omitempty"`
	TranscodedContentType string      `xml:"transcodedContentType,attr,omitempty" json:"transcodedContentType,omitempty"`
	TranscodedSuffix      string      `xml:"transcodedSuffix,attr,omitempty" json:"transcodedSuffix,omitempty"`
	Duration              int         `xml:"duration,attr,omitempty" json:"duration,omitempty"`
	BitRate               int         `xml:"bitRate,attr,omitempty" json:"bitRate,omitempty"`
	BitDepth              int         `xml:"bitDepth,attr,omitempty" json:"bitDepth"`
	SamplingRate          int         `xml:"samplingRate,attr,omitempty" json:"samplingRate"`
	ChannelCount          int         `xml:"channelCount,attr,omitempty" json:"channelCount"`
	Path                  string      `xml:"path,attr,omitempty" json:"path,omitempty"`
	IsVideo               bool        `xml:"isVideo,attr" json:"isVideo"`
	UserRating            int         `xml:"userRating,attr,omitempty" json:"userRating,omitempty"`
	PlayCount             int         `xml:"playCount,attr" json:"playCount"`
	Played                string      `xml:"played,attr,omitempty" json:"played,omitempty"`
	DiscNumber            int         `xml:"discNumber,attr,omitempty" json:"discNumber,omitempty"`
	Created               string      `xml:"created,attr,omitempty" json:"created,omitempty"`
	Starred               string      `xml:"starred,attr,omitempty" json:"starred,omitempty"`
	AlbumID               string      `xml:"albumId,attr,omitempty" json:"albumId,omitempty"`
	ArtistID              string      `xml:"artistId,attr,omitempty" json:"artistId,omitempty"`
	Type                  string      `xml:"type,attr,omitempty" json:"type,omitempty"`
	MediaType             string      `xml:"mediaType,attr,omitempty" json:"mediaType,omitempty"`
	SongCount             int         `xml:"songCount,attr,omitempty" json:"songCount,omitempty"`
	BookmarkPosition      int64       `xml:"bookmarkPosition,attr,omitempty" json:"bookmarkPosition,omitempty"`
	BPM                   int         `xml:"bpm,attr,omitempty" json:"bpm"`
	Comment               string      `xml:"comment,attr,omitempty" json:"comment"`
	SortName              string      `xml:"sortName,attr,omitempty" json:"sortName"`
	MusicBrainzID         string      `xml:"musicBrainzId,attr,omitempty" json:"musicBrainzId"`
	Genres                []ItemGenre `xml:"genres" json:"genres"`
	Artists               []ArtistRef `xml:"artists" json:"artists"`
	DisplayArtist         string      `xml:"displayArtist,attr,omitempty" json:"displayArtist"`
	AlbumArtists          []ArtistRef `xml:"albumArtists" json:"albumArtists"`
	DisplayAlbumArtist    string      `xml:"displayAlbumArtist,attr,omitempty" json:"displayAlbumArtist"`
	DisplayComposer       string      `xml:"displayComposer,attr,omitempty" json:"displayComposer"`
	Moods                 []string    `xml:"moods" json:"moods"`
	ReplayGain            *ReplayGain `xml:"replayGain,omitempty" json:"replayGain,omitempty"`
}

type ArtistID3 struct {
	ID            string `xml:"id,attr" json:"id"`
	Name          string `xml:"name,attr" json:"name"`
	CoverArt      string `xml:"coverArt,attr,omitempty" json:"coverArt,omitempty"`
	AlbumCount    int    `xml:"albumCount,attr" json:"albumCount"`
	Starred       string `xml:"starred,attr,omitempty" json:"starred,omitempty"`
	UserRating    int    `xml:"userRating,attr,omitempty" json:"userRating,omitempty"`
	MusicBrainzID string `xml:"musicBrainzId,attr,omitempty" json:"musicBrainzId"`
	SortName      string `xml:"sortName,attr,omitempty" json:"sortName"`
}

type ArtistsID3 struct {
	IgnoredArticles string     `xml:"ignoredArticles,attr" json:"ignoredArticles"`
	Index           []IndexID3 `xml:"index" json:"index"`
}

type IndexID3 struct {
	Name    string      `xml:"name,attr" json:"name"`
	Artists []ArtistID3 `xml:"artist" json:"artist"`
}

type ArtistWithAlbumsID3 struct {
	ArtistID3
	Albums []AlbumID3 `xml:"album" json:"album"`
}

type DiscTitle struct {
	Disc  int    `xml:"disc,attr" json:"disc"`
	Title string `xml:"title,attr" json:"title"`
}

type AlbumID3 struct {
	ID            string      `xml:"id,attr" json:"id"`
	Name          string      `xml:"name,attr" json:"name"`
	Artist        string      `xml:"artist,attr,omitempty" json:"artist,omitempty"`
	ArtistID      string      `xml:"artistId,attr,omitempty" json:"artistId,omitempty"`
	CoverArt      string      `xml:"coverArt,attr,omitempty" json:"coverArt,omitempty"`
	SongCount     int         `xml:"songCount,attr" json:"songCount"`
	Duration      int         `xml:"duration,attr" json:"duration"`
	PlayCount     int         `xml:"playCount,attr" json:"playCount"`
	Created       string      `xml:"created,attr" json:"created"`
	Starred       string      `xml:"starred,attr,omitempty" json:"starred,omitempty"`
	Year          int         `xml:"year,attr,omitempty" json:"year,omitempty"`
	Genre         string      `xml:"genre,attr,omitempty" json:"genre,omitempty"`
	Played        string      `xml:"played,attr,omitempty" json:"played,omitempty"`
	UserRating    int         `xml:"userRating,attr,omitempty" json:"userRating"`
	MusicBrainzID string      `xml:"musicBrainzId,attr,omitempty" json:"musicBrainzId"`
	Genres        []ItemGenre `xml:"genres" json:"genres"`
	Artists       []ArtistRef `xml:"artists" json:"artists"`
	DisplayArtist string      `xml:"displayArtist,attr,omitempty" json:"displayArtist"`
	SortName      string      `xml:"sortName,attr,omitempty" json:"sortName"`
	IsCompilation bool        `xml:"isCompilation,attr" json:"isCompilation"`
	ReleaseDate   *ItemDate   `xml:"releaseDate,omitempty" json:"releaseDate,omitempty"`
	DiscTitles    []DiscTitle `xml:"discTitles" json:"discTitles"`
}

type AlbumWithSongsID3 struct {
	AlbumID3
	Songs []Child `xml:"song" json:"song"`
}

type ArtistInfo struct {
	Biography      string   `xml:"biography,omitempty" json:"biography,omitempty"`
	MusicBrainzID  string   `xml:"musicBrainzId,omitempty" json:"musicBrainzId,omitempty"`
	LastFmURL      string   `xml:"lastFmUrl,omitempty" json:"lastFmUrl,omitempty"`
	SmallImageURL  string   `xml:"smallImageUrl,omitempty" json:"smallImageUrl,omitempty"`
	MediumImageURL string   `xml:"mediumImageUrl,omitempty" json:"mediumImageUrl,omitempty"`
	LargeImageURL  string   `xml:"largeImageUrl,omitempty" json:"largeImageUrl,omitempty"`
	SimilarArtists []Artist `xml:"similarArtist" json:"similarArtist,omitempty"`
}

type ArtistInfo2 struct {
	Biography      string      `xml:"biography,omitempty" json:"biography,omitempty"`
	MusicBrainzID  string      `xml:"musicBrainzId,omitempty" json:"musicBrainzId,omitempty"`
	LastFmURL      string      `xml:"lastFmUrl,omitempty" json:"lastFmUrl,omitempty"`
	SmallImageURL  string      `xml:"smallImageUrl,omitempty" json:"smallImageUrl,omitempty"`
	MediumImageURL string      `xml:"mediumImageUrl,omitempty" json:"mediumImageUrl,omitempty"`
	LargeImageURL  string      `xml:"largeImageUrl,omitempty" json:"largeImageUrl,omitempty"`
	SimilarArtists []ArtistID3 `xml:"similarArtist" json:"similarArtist,omitempty"`
}

type AlbumInfo struct {
	Notes          string `xml:"notes,omitempty" json:"notes,omitempty"`
	MusicBrainzID  string `xml:"musicBrainzId,omitempty" json:"musicBrainzId,omitempty"`
	LastFmURL      string `xml:"lastFmUrl,omitempty" json:"lastFmUrl,omitempty"`
	SmallImageURL  string `xml:"smallImageUrl,omitempty" json:"smallImageUrl,omitempty"`
	MediumImageURL string `xml:"mediumImageUrl,omitempty" json:"mediumImageUrl,omitempty"`
	LargeImageURL  string `xml:"largeImageUrl,omitempty" json:"largeImageUrl,omitempty"`
}

type Songs struct {
	Songs []Child `xml:"song" json:"song"`
}

type AlbumList struct {
	Albums []Child `xml:"album" json:"album"`
}

type AlbumList2 struct {
	Albums []AlbumID3 `xml:"album" json:"album"`
}

type NowPlaying struct {
	Entries []NowPlayingEntry `xml:"entry" json:"entry"`
}

type NowPlayingEntry struct {
	Child
	Username   string `xml:"username,attr" json:"username"`
	MinutesAgo int    `xml:"minutesAgo,attr" json:"minutesAgo"`
	PlayerID   int    `xml:"playerId,attr" json:"playerId"`
	PlayerName string `xml:"playerName,attr,omitempty" json:"playerName,omitempty"`
}

type Starred struct {
	Artists []Artist `xml:"artist" json:"artist"`
	Albums  []Child  `xml:"album" json:"album"`
	Songs   []Child  `xml:"song" json:"song"`
}

type Starred2 struct {
	Artists []ArtistID3 `xml:"artist" json:"artist"`
	Albums  []AlbumID3  `xml:"album" json:"album"`
	Songs   []Child     `xml:"song" json:"song"`
}

type SearchResult struct {
	Offset    int     `xml:"offset,attr" json:"offset"`
	TotalHits int     `xml:"totalHits,attr" json:"totalHits"`
	Matches   []Child `xml:"match" json:"match"`
}

type SearchResult2 struct {
	Artists []Artist `xml:"artist" json:"artist"`
	Albums  []Child  `xml:"album" json:"album"`
	Songs   []Child  `xml:"song" json:"song"`
}

type SearchResult3 struct {
	Artists []ArtistID3 `xml:"artist" json:"artist"`
	Albums  []AlbumID3  `xml:"album" json:"album"`
	Songs   []Child     `xml:"song" json:"song"`
}

type Playlists struct {
	Playlists []Playlist `xml:"playlist" json:"playlist"`
}

type Playlist struct {
	ID        string `xml:"id,attr" json:"id"`
	Name      string `xml:"name,attr" json:"name"`
	Comment   string `xml:"comment,attr,omitempty" json:"comment,omitempty"`
	Owner     string `xml:"owner,attr,omitempty" json:"owner,omitempty"`
	Public    bool   `xml:"public,attr" json:"public"`
	SongCount int    `xml:"songCount,attr" json:"songCount"`
	Duration  int    `xml:"duration,attr" json:"duration"`
	Created   string `xml:"created,attr" json:"created"`
	Changed   string `xml:"changed,attr" json:"changed"`
	CoverArt  string `xml:"coverArt,attr,omitempty" json:"coverArt,omitempty"`
	Readonly  bool   `xml:"readonly,attr" json:"readonly"`
}

type PlaylistWithSongs struct {
	Playlist
	Entries []Child `xml:"entry" json:"entry"`
}

type Lyrics struct {
	Artist string `xml:"artist,attr,omitempty" json:"artist,omitempty"`
	Title  string `xml:"title,attr,omitempty" json:"title,omitempty"`
	Value  string `xml:",chardata" json:"value"`
}

type LyricsList struct {
	StructuredLyrics []StructuredLyrics `xml:"structuredLyrics" json:"structuredLyrics"`
}

type StructuredLyrics struct {
	Kind          string      `xml:"kind,attr,omitempty" json:"kind,omitempty"`
	DisplayArtist string      `xml:"displayArtist,attr,omitempty" json:"displayArtist,omitempty"`
	DisplayTitle  string      `xml:"displayTitle,attr,omitempty" json:"displayTitle,omitempty"`
	Lang          string      `xml:"lang,attr" json:"lang"`
	Offset        int64       `xml:"offset,attr,omitempty" json:"offset,omitempty"`
	Synced        bool        `xml:"synced,attr" json:"synced"`
	Lines         []LyricLine `xml:"line" json:"line"`
	CueLines      []CueLine   `xml:"cueLine" json:"cueLine,omitempty"`
}

type LyricLine struct {
	Start *int64 `xml:"start,attr,omitempty" json:"start,omitempty"`
	End   *int64 `xml:"end,attr,omitempty" json:"end,omitempty"`
	Value string `xml:",chardata" json:"value"`
}

type CueLine struct {
	Index int    `xml:"index,attr" json:"index"`
	Start int64  `xml:"start,attr" json:"start"`
	End   *int64 `xml:"end,attr,omitempty" json:"end,omitempty"`
	Value string `xml:"value,attr" json:"value"`
	Cues  []Cue  `xml:"cue" json:"cue"`
}

type Cue struct {
	Start     int64  `xml:"start,attr" json:"start"`
	End       *int64 `xml:"end,attr,omitempty" json:"end,omitempty"`
	ByteStart int    `xml:"byteStart,attr" json:"byteStart"`
	ByteEnd   int    `xml:"byteEnd,attr" json:"byteEnd"`
	Value     string `xml:",chardata" json:"value"`
}

type Bookmarks struct {
	Bookmarks []Bookmark `xml:"bookmark" json:"bookmark"`
}

type Bookmark struct {
	Position int64  `xml:"position,attr" json:"position"`
	Username string `xml:"username,attr" json:"username"`
	Comment  string `xml:"comment,attr,omitempty" json:"comment,omitempty"`
	Created  string `xml:"created,attr" json:"created"`
	Changed  string `xml:"changed,attr" json:"changed"`
	Entry    Child  `xml:"entry" json:"entry"`
}

type PlayQueue struct {
	Current   string  `xml:"current,attr,omitempty" json:"current,omitempty"`
	Position  int64   `xml:"position,attr" json:"position"`
	Username  string  `xml:"username,attr" json:"username"`
	Changed   string  `xml:"changed,attr" json:"changed"`
	ChangedBy string  `xml:"changedBy,attr" json:"changedBy"`
	Entries   []Child `xml:"entry" json:"entry"`
}

type PlayQueueByIndex struct {
	CurrentIndex int     `xml:"currentIndex,attr" json:"currentIndex"`
	Position     int64   `xml:"position,attr" json:"position"`
	Username     string  `xml:"username,attr" json:"username"`
	Changed      string  `xml:"changed,attr" json:"changed"`
	ChangedBy    string  `xml:"changedBy,attr" json:"changedBy"`
	Entries      []Child `xml:"entry" json:"entry"`
}

type User struct {
	Username            string  `xml:"username,attr" json:"username"`
	Email               string  `xml:"email,attr,omitempty" json:"email,omitempty"`
	ScrobblingEnabled   bool    `xml:"scrobblingEnabled,attr" json:"scrobblingEnabled"`
	AdminRole           bool    `xml:"adminRole,attr" json:"adminRole"`
	SettingsRole        bool    `xml:"settingsRole,attr" json:"settingsRole"`
	DownloadRole        bool    `xml:"downloadRole,attr" json:"downloadRole"`
	UploadRole          bool    `xml:"uploadRole,attr" json:"uploadRole"`
	PlaylistRole        bool    `xml:"playlistRole,attr" json:"playlistRole"`
	CoverArtRole        bool    `xml:"coverArtRole,attr" json:"coverArtRole"`
	CommentRole         bool    `xml:"commentRole,attr" json:"commentRole"`
	PodcastRole         bool    `xml:"podcastRole,attr" json:"podcastRole"`
	StreamRole          bool    `xml:"streamRole,attr" json:"streamRole"`
	JukeboxRole         bool    `xml:"jukeboxRole,attr" json:"jukeboxRole"`
	ShareRole           bool    `xml:"shareRole,attr" json:"shareRole"`
	VideoConversionRole bool    `xml:"videoConversionRole,attr" json:"videoConversionRole"`
	Folders             []int64 `xml:"folder" json:"folder"`
}

type Users struct {
	Users []User `xml:"user" json:"user"`
}

type ScanStatus struct {
	Scanning    bool   `xml:"scanning,attr" json:"scanning"`
	Count       int64  `xml:"count,attr" json:"count"`
	FolderCount int    `xml:"folderCount,attr" json:"folderCount"`
	LastScan    string `xml:"lastScan,attr,omitempty" json:"lastScan,omitempty"`
}

type InternetRadioStations struct {
	Stations []InternetRadioStation `xml:"internetRadioStation" json:"internetRadioStation"`
}

type InternetRadioStation struct {
	ID          string `xml:"id,attr" json:"id"`
	Name        string `xml:"name,attr" json:"name"`
	StreamURL   string `xml:"streamUrl,attr" json:"streamUrl"`
	HomePageURL string `xml:"homePageUrl,attr,omitempty" json:"homePageUrl,omitempty"`
}

type Podcasts struct {
	Channels []struct{} `xml:"channel" json:"channel"`
}

type NewestPodcasts struct {
	Episodes []struct{} `xml:"episode" json:"episode"`
}

type Shares struct {
	Shares []struct{} `xml:"share" json:"share"`
}

type ChatMessages struct {
	Messages []struct{} `xml:"chatMessage" json:"chatMessage"`
}

type Videos struct {
	Videos []struct{} `xml:"video" json:"video"`
}
