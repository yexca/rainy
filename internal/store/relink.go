package store

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"

	"rainy/internal/model"
)

// RelinkWindow is how far (seconds) a relink candidate's duration may differ from the
// missing track's.
const RelinkWindow = 2.0

// relinkLimit bounds the candidates RelinkCandidates returns.
const relinkLimit = 50

// RelinkCandidate is a live track whose file a missing track could adopt (AdoptFile), with
// the name of its library.
type RelinkCandidate struct {
	Track       model.Track `json:"track"`
	LibraryName string      `json:"libraryName"`
	SameAlbum   bool        `json:"sameAlbum"` // the same album id as the missing track (else the same artist)
}

// TracksWithUserData returns which of ids someone has used: a track annotation with a star,
// a rating or plays, a bookmark, a play history row or a playlist entry. It reports only
// that, never whose data it is.
func (s *Store) TracksWithUserData(ctx context.Context, ids []string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, chunk := range chunks(dedupe(ids)) {
		ph, args := placeholders(len(chunk)), anys(chunk)
		var got []string
		if err := s.db.R.SelectContext(ctx, &got,
			`SELECT item_id FROM annotations WHERE item_type = 'track' AND item_id IN (`+ph+`)
				AND (starred_at IS NOT NULL OR rating > 0 OR play_count > 0)
			UNION SELECT track_id FROM bookmarks WHERE track_id IN (`+ph+`)
			UNION SELECT track_id FROM play_history WHERE track_id IN (`+ph+`)
			UNION SELECT track_id FROM playlist_tracks WHERE track_id IN (`+ph+`)`,
			append(append(append(append([]any{}, args...), args...), args...), args...)...); err != nil {
			return nil, err
		}
		for _, id := range got {
			out[id] = true
		}
	}
	return out, nil
}

// RelinkCandidates returns the live tracks, readable in ctx, whose file the missing track id
// could adopt: the same title (case-insensitive, trimmed) and a duration within RelinkWindow,
// on the same album, or else by the same artist (artist or album artist). Same-album tracks
// come first, then the smallest duration difference, then the path. An unknown id yields
// ErrNotFound; a live or trashed track yields ErrConflict.
func (s *Store) RelinkCandidates(ctx context.Context, id, userID string) ([]RelinkCandidate, error) {
	var src struct {
		Title         string  `db:"title"`
		Duration      float64 `db:"duration"`
		AlbumID       string  `db:"album_id"`
		ArtistID      string  `db:"artist_id"`
		AlbumArtistID string  `db:"album_artist_id"`
		Missing       bool    `db:"missing"`
		Trashed       bool    `db:"trashed"`
	}
	if err := s.db.R.GetContext(ctx, &src, `SELECT title, duration, album_id, artist_id, album_artist_id, missing,
		`+trashedCond+` AS trashed FROM `+TracksFrom(ctx)+` t WHERE id = ?`, id); err != nil {
		return nil, notFound(err)
	}
	if err := relinkSource(src.Missing, src.Trashed); err != nil {
		return nil, err
	}
	artists := dedupe([]string{src.ArtistID, src.AlbumArtistID})
	var rows []struct {
		ID       string  `db:"id"`
		Title    string  `db:"title"`
		Duration float64 `db:"duration"`
		AlbumID  string  `db:"album_id"`
		Path     string  `db:"path"`
		Library  string  `db:"library"`
	}
	ph := placeholders(len(artists))
	args := append([]any{id, src.Duration - RelinkWindow, src.Duration + RelinkWindow, src.AlbumID}, anys(artists)...)
	args = append(args, anys(artists)...)
	if err := s.db.R.SelectContext(ctx, &rows, `SELECT t.id, t.title, t.duration, t.album_id, t.path, l.name AS library
		FROM `+TracksFrom(ctx)+` t JOIN libraries l ON l.id = t.library_id
		WHERE t.missing = 0 AND t.id != ? AND t.duration BETWEEN ? AND ?
			AND (t.album_id = ? OR t.artist_id IN (`+ph+`) OR t.album_artist_id IN (`+ph+`))`, args...); err != nil {
		return nil, err
	}
	type pick struct {
		id, library, path string
		sameAlbum         bool
		diff              float64
	}
	title := strings.TrimSpace(src.Title)
	var picks []pick
	for _, r := range rows {
		if strings.EqualFold(strings.TrimSpace(r.Title), title) {
			picks = append(picks, pick{r.ID, r.Library, r.Path, r.AlbumID == src.AlbumID, math.Abs(r.Duration - src.Duration)})
		}
	}
	sort.Slice(picks, func(i, j int) bool {
		a, b := picks[i], picks[j]
		if a.sameAlbum != b.sameAlbum {
			return a.sameAlbum
		}
		if a.diff != b.diff {
			return a.diff < b.diff
		}
		if a.path != b.path {
			return a.path < b.path
		}
		return a.id < b.id
	})
	if len(picks) > relinkLimit {
		picks = picks[:relinkLimit]
	}
	ids := make([]string, len(picks))
	for i, p := range picks {
		ids[i] = p.id
	}
	tracks, err := s.GetTracks(ctx, ids, userID)
	if err != nil {
		return nil, err
	}
	out := make([]RelinkCandidate, 0, len(tracks))
	for i := range tracks {
		for _, p := range picks {
			if p.id == tracks[i].ID {
				out = append(out, RelinkCandidate{Track: tracks[i], LibraryName: p.library, SameAlbum: p.sameAlbum})
				break
			}
		}
	}
	return out, nil
}

// relinkSource checks that a track may adopt another file: missing and not in the trash.
func relinkSource(missing, trashed bool) error {
	switch {
	case !missing:
		return fmt.Errorf("%w: the track's file is not missing", ErrConflict)
	case trashed:
		return fmt.Errorf("%w: the track is in the trash; restore it from there", ErrConflict)
	}
	return nil
}
