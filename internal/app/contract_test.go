package app

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"

	"rainy/internal/artwork"
	"rainy/internal/events"
	"rainy/internal/listening"
	"rainy/internal/lxmusic"
	"rainy/internal/lyrics"
	"rainy/internal/manage"
	"rainy/internal/metasearch"
	"rainy/internal/nowplaying"
	"rainy/internal/recommend"
	"rainy/internal/scanner"
	"rainy/internal/scrobble"
	"rainy/internal/store"
	"rainy/internal/ytdlp"
)

// TestServiceJSONMatchesTSContract locks the JSON names of the non-model types that the
// native API serialises directly to the TypeScript contract (docs/architecture/contract.md §8). The
// model types are checked in internal/model.
func TestServiceJSONMatchesTSContract(t *testing.T) {
	cases := []struct {
		name string
		v    any
		want string
	}{
		{"LibraryStats", store.LibraryStats{}, `tracks albums artists genres playlists users missingTracks
			totalDuration totalSize formats playsLast30Days`},
		{"FormatStat", store.FormatStat{}, `suffix count size`},
		{"SearchResult", store.SearchResult{}, `artists albums tracks`},
		{"ScanStatus", scanner.Status{}, `scanning full libraryId phase filesSeen added updated removed moved
			errors startedAt finishedAt lastError failures`},
		{"ScanFailure", scanner.Failure{}, `libraryId path reason format`},
		{"CoverColors", artwork.Colors{}, `main vivid glow`},
		{"Oklch", artwork.Oklch{}, `l c h`},
		{"Lyrics", lyrics.Display{}, `synced lines source raw offset lang`},
		{"LyricsLine", lyrics.DisplayLine{Words: []lyrics.Word{{}}}, `start text lang translations words`},
		{"LyricsTranslation", lyrics.Translation{}, `text lang`},
		{"LyricsWord", lyrics.Word{}, `start end text`},
		{"NowPlayingEntry", nowplaying.Entry{}, `userId username trackId player since`},
		{"ServerEvent", events.Event{}, `type data`},
		{"LibraryEventData", events.LibraryData{}, `reason`},
		{"MetadataResult", metasearch.Result{}, `provider id title artists album albumArtist trackNumber trackTotal
			discNumber discTotal date genre duration coverUrl thumbUrl`},
		{"MetadataLyrics", metasearch.Lyrics{}, `text translation`},
		{"MetadataProvider", metasearch.ProviderInfo{}, `id lyrics regions`},
		{"TrackTags", manage.TrackTags{}, `track tags pictures file writable lyrics lrc lrcFile lrcShared lyricsPriority`},
		{"DownloadJob", manage.DownloadJob{}, `id kind url site title status phase progress item items speed eta error
			libraryId dir organize review format playlist needsPlaylist trackIds untagged stagedIds errors createdBy createdAt startedAt finishedAt online`},
		{"StagedItem", manage.StagedItem{}, `id kind source site title name format size duration libraryId dir organize
			createdBy createdAt tags hasCover target error conflict`},
		{"StagedConflict", manage.StagedConflict{}, `exists sameSource similar`},
		{"StagedMatch", manage.StagedMatch{}, `trackId libraryId path`},
		{"StagedImportResult", manage.StagedImportResult{}, `imported skipped errors updated untagged`},
		{"StagedError", manage.StagedError{}, `id error`},
		{"FolderEntry", manage.FolderEntry{}, `name path trackCount hasSubfolders`},
		{"FileEntry", manage.FileEntry{}, `name path size mtime isAudio isImage trackId track`},
		{"FolderListing", manage.FolderListing{}, `libraryId dir parent writable folders files`},
		{"FolderTextPreview", manage.FolderTextPreview{}, `name path size mtime content truncated`},
		{"OnlineJob", manage.OnlineJob{}, `song quality got source lyrics cover`},
		{"OnlineSong", lxmusic.Song{}, `platform id title artists album albumId duration coverUrl qualities extra pageUrl`},
		{"OnlineQuality", lxmusic.Quality{Hash: "x"}, `type size hash`},
		{"OnlineSearchResult", lxmusic.SearchResult{}, `items total page limit`},
		{"LxSource", lxmusic.SourceInfo{}, `id name description version author homepage sourceUrl size enabled position
			allowUpdateAlert platforms status error updateAlert loadedAt createdAt updatedAt`},
		{"LxSourcePlatform", lxmusic.PlatformQualities{}, `platform qualities`},
		{"LxSourceUpdateAlert", lxmusic.UpdateAlert{}, `log url at`},
		{"CookieInfo", ytdlp.CookieInfo{}, `site configured count signedIn expiresAt updatedAt via refreshable checkedAt refreshedAt refreshError`},
		{"CookieSaveResult", ytdlp.CookieSaveResult{}, `site configured count signedIn expiresAt updatedAt via refreshable checkedAt
			refreshedAt refreshError dropped`},
		{"BilibiliQR", ytdlp.QRState{}, `state error expiresAt qr`},
		{"YtdlpInstallState", ytdlp.InstallState{}, `running error finishedAt`},
		{"ListeningReport", listening.Report{}, `period from to days tz bucket firstPlayAt totals previous change newTracks newArtists activeDays
			longestStreak timeline clock busiest topArtists topAlbums topTracks topGenres clients`},
		{"ListeningTotals", store.ListeningTotals{}, `plays duration tracks artists albums`},
		{"ListeningReport change", listening.Change{}, `plays duration`},
		{"ListeningReport busiest", listening.Busiest{}, `weekday hour`},
		{"ListeningBucket", listening.Bucket{}, `start plays duration`},
		{"ListeningTopEntry", listening.TopEntry{}, `id name artist plays duration coverArt available`},
		{"ListeningTopTrack", listening.TopTrack{}, `id name artist plays duration coverArt available track`},
		{"DailyMix", recommend.DailyMix{}, `date createdAt tracks`},
		{"WeeklyMix", recommend.WeeklyMix{}, `week createdAt tracks`},
		{"SongPicks", recommend.SongPicks{}, `quick tryNew onRepeat rediscover reasons`},
		{"PickReason", recommend.PickReason{}, `kind name`},
		{"ScrobbleAccount", scrobble.AccountStatus{}, `service available linked needsRelink username enabled queued lastError
			lastErrorAt lastSentAt linkedAt`},
		{"ScrobblingAdmin", scrobble.AdminInfo{}, `lastfm listenBrainz`},
		{"LastfmAdmin", scrobble.LastfmAdmin{}, `enabled apiKey hasSecret configured users`},
		{"ListenBrainzAdmin", scrobble.ListenBrainzAdmin{}, `enabled users`},
		{"YtdlpInfo (status fields)", ytdlp.Status{}, `managed installed version error latest checkedAt asset jsRuntime ffmpeg install`},
	}
	for _, c := range cases {
		b, err := json.Marshal(c.v)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]json.RawMessage
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatalf("%s: not an object: %s", c.name, b)
		}
		got := make([]string, 0, len(m))
		for k := range m {
			got = append(got, k)
		}
		sort.Strings(got)
		want := strings.Fields(c.want)
		sort.Strings(want)
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s JSON keys\n got: %v\nwant: %v", c.name, got, want)
		}
	}
}
