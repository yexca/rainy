package scanner

import (
	"path"
	"strings"

	"rainy/internal/model"
	"rainy/internal/tags"
	"rainy/internal/util"
)

// Fallback names for missing tags (docs/architecture/contract.md §5.8).
const (
	UnknownAlbum  = "[Unknown Album]"
	UnknownArtist = "[Unknown Artist]"
	VariousArtist = "Various Artists"
)

// buildTrack converts file info and metadata into a track row (without id), applying the
// fallbacks: title ← file name without extension; album ← "[Unknown Album]"; artist ←
// "[Unknown Artist]"; album artist ← ALBUMARTIST, else "Various Artists" for compilations,
// else the artist (groupAlbums settles the album once the other tracks of the album are
// known). Artists and AlbumArtists hold one artist per value of the multi-valued tags, each
// value also split on settings.ArtistSeparators (model.DefaultArtistSeparators by default) except inside the names of
// settings.ArtistSplitExceptions; Artist and AlbumArtist keep the joined tags for display.
// Genres are split on settings.GenreSeparators. created_at (only used on first discovery) =
// min(mtime, now).
func buildTrack(libraryID int64, f fileInfo, m *tags.Metadata, set model.Settings) model.Track {
	now := util.NowMs()
	_, filename, _ := util.PathParts(f.rel)
	title := m.Title
	if title == "" {
		title = strings.TrimSpace(strings.TrimSuffix(filename, path.Ext(filename)))
		if title == "" {
			title = filename
		}
	}
	album := util.FirstNonEmpty(m.Album, UnknownAlbum)
	seps, keep := set.ArtistSeparatorList(), set.ArtistSplitExceptionList()
	artistNames := util.SplitArtists(tagValues(m.Artists, m.Artist), seps, keep)
	albumArtistTags := util.SplitArtists(tagValues(m.AlbumArtists, m.AlbumArtist), seps, keep)
	artist := util.FirstNonEmpty(m.Artist, m.AlbumArtist, UnknownArtist)
	switch {
	case len(artistNames) > 0:
	case len(albumArtistTags) > 0:
		artistNames = albumArtistTags
	default:
		artistNames = []string{UnknownArtist}
	}
	albumArtist, albumArtistNames := m.AlbumArtist, albumArtistTags
	if albumArtist == "" || len(albumArtistNames) == 0 {
		if m.Compilation {
			albumArtist, albumArtistNames = VariousArtist, []string{VariousArtist}
		} else {
			albumArtist, albumArtistNames = artist, artistNames
		}
	}
	artists, albumArtists := artistRefs(artistNames), artistRefs(albumArtistNames)
	genres := util.SplitMulti(m.Genres, set.GenreSeparators)

	bitrate := m.Bitrate
	if bitrate == 0 && m.Duration > 0 {
		bitrate = int(float64(f.size) * 8 / m.Duration / 1000)
	}
	created := f.mtime
	if created <= 0 || created > now {
		created = now
	}

	return model.Track{
		LibraryID:        libraryID,
		Path:             f.rel,
		Size:             f.size,
		Mtime:            f.mtime,
		Title:            title,
		Album:            album,
		Artist:           artist,
		AlbumArtist:      albumArtist,
		AlbumID:          util.AlbumID(albumArtist, album),
		ArtistID:         artists[0].ID,
		AlbumArtistID:    albumArtists[0].ID,
		AlbumArtistTag:   m.AlbumArtist,
		Artists:          artists,
		AlbumArtists:     albumArtists,
		TrackNumber:      m.TrackNumber,
		TrackTotal:       m.TrackTotal,
		DiscNumber:       m.DiscNumber,
		DiscTotal:        m.DiscTotal,
		DiscSubtitle:     m.DiscSubtitle,
		Year:             m.Year,
		Date:             m.Date,
		OriginalYear:     m.OriginalYear,
		Genres:           genres,
		Genre:            strings.Join(genres, model.GenreJoiner),
		Composer:         m.Composer,
		Comment:          m.Comment,
		Lyrics:           m.Lyrics,
		HasLrc:           f.hasLrc,
		BPM:              m.BPM,
		Compilation:      m.Compilation,
		Duration:         m.Duration,
		Bitrate:          bitrate,
		SampleRate:       m.SampleRate,
		BitDepth:         m.BitDepth,
		Channels:         m.Channels,
		Codec:            m.Codec,
		HasCover:         m.HasPicture,
		CoverHash:        m.PictureHash,
		RGTrackGain:      m.RGTrackGain,
		RGTrackPeak:      m.RGTrackPeak,
		RGAlbumGain:      m.RGAlbumGain,
		RGAlbumPeak:      m.RGAlbumPeak,
		MbzTrackID:       m.MbzTrackID,
		MbzAlbumID:       m.MbzAlbumID,
		MbzArtistID:      m.MbzArtistID,
		MbzAlbumArtistID: m.MbzAlbumArtistID,
		SortTitle:        m.SortTitle,
		SortAlbum:        m.SortAlbum,
		SortArtist:       m.SortArtist,
		SortAlbumArtist:  m.SortAlbumArtist,
		CreatedAt:        created,
		UpdatedAt:        now,
	}
}

// tagValues returns the values of a multi-valued tag, or its joined string as one value
// when the values are not known.
func tagValues(values []string, joined string) []string {
	if len(values) == 0 && joined != "" {
		return []string{joined}
	}
	return values
}

// artistRefs links each artist name to its id.
func artistRefs(names []string) []model.ArtistRef {
	out := make([]model.ArtistRef, len(names))
	for i, n := range names {
		out[i] = model.ArtistRef{ID: util.ArtistID(n), Name: n}
	}
	return out
}

// sameNames reports whether two artist lists name the same artists, spelled the same way.
func sameNames(a, b []model.ArtistRef) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Name != b[i].Name {
			return false
		}
	}
	return true
}

// grouped reports whether groupAlbums may change a track's album artist and album id: the
// track has a MusicBrainz album id, or its album artist comes from the last fallback (no
// ALBUMARTIST tag, not a compilation).
func grouped(t *model.Track) bool {
	return t.MbzAlbumID != "" || (t.AlbumArtistTag == "" && !t.Compilation)
}

// sameContent reports whether a freshly built track equals the stored row in everything
// the scanner derives from the file except the picture hash (used by full scans to avoid
// needless updates; a hash alone is written by Store.SetCoverHashes). The album artist and
// album id of two grouped tracks are left to groupAlbums.
func sameContent(old *model.Track, n *model.Track) bool {
	eqf := func(a, b *float64) bool {
		if a == nil || b == nil {
			return a == nil && b == nil
		}
		return *a == *b
	}
	sameAlbumArtist := (grouped(old) && grouped(n)) ||
		(old.AlbumArtist == n.AlbumArtist && old.AlbumID == n.AlbumID && old.AlbumArtistID == n.AlbumArtistID &&
			sameNames(old.AlbumArtists, n.AlbumArtists))
	return !old.Missing && old.LibraryID == n.LibraryID && old.Path == n.Path && old.Size == n.Size &&
		old.Mtime == n.Mtime && old.Title == n.Title && old.Album == n.Album && old.Artist == n.Artist &&
		sameNames(old.Artists, n.Artists) &&
		sameAlbumArtist && old.AlbumArtistTag == n.AlbumArtistTag && old.ArtistID == n.ArtistID &&
		old.TrackNumber == n.TrackNumber && old.TrackTotal == n.TrackTotal &&
		old.DiscNumber == n.DiscNumber && old.DiscTotal == n.DiscTotal && old.DiscSubtitle == n.DiscSubtitle &&
		old.Year == n.Year && old.Date == n.Date && old.OriginalYear == n.OriginalYear && old.Genre == n.Genre &&
		old.Composer == n.Composer && old.Comment == n.Comment && old.Lyrics == n.Lyrics && old.HasLrc == n.HasLrc &&
		old.BPM == n.BPM && old.Compilation == n.Compilation && old.Duration == n.Duration && old.Bitrate == n.Bitrate &&
		old.SampleRate == n.SampleRate && old.BitDepth == n.BitDepth && old.Channels == n.Channels &&
		old.Codec == n.Codec && old.HasCover == n.HasCover && eqf(old.RGTrackGain, n.RGTrackGain) &&
		eqf(old.RGTrackPeak, n.RGTrackPeak) && eqf(old.RGAlbumGain, n.RGAlbumGain) && eqf(old.RGAlbumPeak, n.RGAlbumPeak) &&
		old.MbzTrackID == n.MbzTrackID && old.MbzAlbumID == n.MbzAlbumID && old.MbzArtistID == n.MbzArtistID &&
		old.MbzAlbumArtistID == n.MbzAlbumArtistID && old.SortTitle == n.SortTitle && old.SortAlbum == n.SortAlbum &&
		old.SortArtist == n.SortArtist && old.SortAlbumArtist == n.SortAlbumArtist
}
