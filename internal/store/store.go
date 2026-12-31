// Package store holds the SQL that services share: docs/architecture/contract.md §5.4.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jmoiron/sqlx"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"rainy/internal/db"
	"rainy/internal/model"
	"rainy/internal/util"
)

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
	ErrInvalid  = errors.New("invalid argument")
	ErrOutdated = errors.New("outdated: something newer is stored")
)

type Store struct {
	db         *db.DB
	programs   programCache
	aggregates aggregateState
}

func New(d *db.DB) *Store { return &Store{db: d} }

func (s *Store) DB() *db.DB { return s.db }

// Bound parameters per statement, below SQLite's limit.
const maxVars = 500

func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.Repeat("?, ", n-1) + "?"
}

func chunks[T any](ids []T) [][]T {
	var out [][]T
	for len(ids) > maxVars {
		out = append(out, ids[:maxVars])
		ids = ids[maxVars:]
	}
	if len(ids) > 0 {
		out = append(out, ids)
	}
	return out
}

func anys[T any](v []T) []any {
	out := make([]any, len(v))
	for i := range v {
		out[i] = v[i]
	}
	return out
}

func dedupe(v []string) []string {
	seen := make(map[string]bool, len(v))
	out := make([]string, 0, len(v))
	for _, s := range v {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func constraint(err error, what string) error {
	var se *sqlite.Error
	if errors.As(err, &se) {
		switch se.Code() {
		case sqlite3.SQLITE_CONSTRAINT_UNIQUE, sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY:
			return fmt.Errorf("%w: %s already exists", ErrConflict, what)
		}
	}
	return err
}

func requireAffected(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

type where struct {
	conds []string
	args  []any
}

func (w *where) add(cond string, args ...any) {
	w.conds = append(w.conds, cond)
	w.args = append(w.args, args...)
}

func (w *where) in(col string, ids []string) {
	if len(ids) == 0 {
		w.add("0")
		return
	}
	w.add(col+" IN ("+placeholders(len(ids))+")", anys(ids)...)
}

func (w *where) sql() string {
	if len(w.conds) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(w.conds, " AND ")
}

func limitClause(offset, limit int) string {
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		if offset == 0 {
			return ""
		}
		return fmt.Sprintf(" LIMIT -1 OFFSET %d", offset)
	}
	return fmt.Sprintf(" LIMIT %d OFFSET %d", limit, offset)
}

// Under a sort that walks no index SQLite computes every column of every match before LIMIT, so the page is
// picked by id first. Both queries need the same aliases; the id tiebreak makes the order total.
func pageOf(idCol, from, order string, offset, limit int) string {
	return " WHERE " + idCol + " IN (SELECT " + idCol + " FROM " + from + order + limitClause(offset, limit) + ")" + order
}

type sortSpec struct {
	expr      string
	desc      bool
	nullsLast bool
	with      []string // secondary expressions in expr's direction, NULLs last
	then      []string // further expressions (always ascending)
}

func orderBy(spec sortSpec, order, tiebreak string, seed uint32) string {
	if spec.expr == "RANDOM()" {
		if seed == 0 {
			return " ORDER BY RANDOM()"
		}
		return fmt.Sprintf(" ORDER BY %s(%s, %d), %s", db.ShuffleFunc, tiebreak, seed, tiebreak)
	}
	desc := spec.desc
	switch strings.ToLower(order) {
	case "asc":
		desc = false
	case "desc":
		desc = true
	}
	dir := " ASC"
	if desc {
		dir = " DESC"
	}
	parts := []string{spec.expr + dir}
	if spec.nullsLast {
		parts[0] += " NULLS LAST"
	}
	for _, e := range spec.with {
		parts = append(parts, e+dir+" NULLS LAST")
	}
	parts = append(parts, spec.then...)
	parts = append(parts, tiebreak)
	return " ORDER BY " + strings.Join(parts, ", ")
}

func validItemType(t string) error {
	switch t {
	case "track", "album", "artist":
		return nil
	}
	return fmt.Errorf("%w: item type %q (want track|album|artist)", ErrInvalid, t)
}

const annotationCols = `an.starred_at AS starred_at, COALESCE(an.rating, 0) AS rating,
	COALESCE(an.play_count, 0) AS play_count, COALESCE(an.played_at, 0) AS played_at`

// Binds the user id.
func annotationJoin(itemType, idCol string) string {
	return ` LEFT JOIN annotations an ON an.user_id = ? AND an.item_type = '` + itemType + `' AND an.item_id = ` + idCol
}

// Hex SHA-256; shorter values ("" or tags.PictureHashUnreadable) are never shared.
const coverHashLen = 64

func coverHashVersion(hash string) int64 {
	v, _ := strconv.ParseInt(hash[:12], 16, 64)
	return v
}

func CoverVersionMatches(t *model.Track, v int64) bool {
	if v == t.UpdatedAt {
		return true
	}
	return t.HasCover && !t.Missing && len(t.CoverHash) == coverHashLen && coverHashVersion(t.CoverHash) == v
}

func fillTrack(t *model.Track) {
	fillTrackArtists(t)
	t.Fill()
	t.ContentType = util.MimeType(t.Suffix)
	t.Lossless = util.IsLossless(t.Suffix, t.Codec, t.BitDepth)
	t.Instrumental = !t.Program && util.IsInstrumentalTitle(t.Title)
	t.ReleaseDate = util.ReleaseDate(t.Date, t.Year)
	switch {
	case t.HasCover && t.CoverRef != "" && len(t.CoverHash) == coverHashLen:
		t.CoverArt = util.CoverArtID(util.CoverKindTrack, t.CoverRef, coverHashVersion(t.CoverHash))
	case t.HasCover:
		t.CoverArt = util.CoverArtID(util.CoverKindTrack, t.ID, t.UpdatedAt)
	default:
		v := t.AlbumUpdatedAt
		if v == 0 {
			v = t.UpdatedAt
		}
		t.CoverArt = util.CoverArtID(util.CoverKindAlbum, t.AlbumID, v)
	}
}

func fillTracks(ts []model.Track) []model.Track {
	if ts == nil {
		return []model.Track{}
	}
	for i := range ts {
		fillTrack(&ts[i])
	}
	return ts
}

func fillAlbum(a *model.Album) {
	fillAlbumArtists(a)
	a.Fill()
	a.CoverArt = util.CoverArtID(util.CoverKindAlbum, a.ID, a.UpdatedAt)
}

func fillAlbums(as []model.Album) []model.Album {
	if as == nil {
		return []model.Album{}
	}
	for i := range as {
		fillAlbum(&as[i])
	}
	return as
}

func fillArtist(a *model.Artist) {
	a.Fill()
	a.CoverArt = util.CoverArtID(util.CoverKindArtist, a.ID, a.UpdatedAt)
}

func fillArtists(as []model.Artist) []model.Artist {
	if as == nil {
		return []model.Artist{}
	}
	for i := range as {
		fillArtist(&as[i])
	}
	return as
}

func fillPlaylist(p *model.Playlist) {
	p.CoverArt = util.CoverArtID(util.CoverKindPlaylist, p.ID, max(p.UpdatedAt, p.AlbumsUpdatedAt))
}

type queryer interface {
	sqlx.QueryerContext
	sqlx.ExecerContext
	GetContext(ctx context.Context, dest any, query string, args ...any) error
	SelectContext(ctx context.Context, dest any, query string, args ...any) error
}

var (
	_ queryer = (*sqlx.DB)(nil)
	_ queryer = (*sqlx.Tx)(nil)
)

// Strictly increases, so that cover-art versions always change. Binds now twice.
const bumpVersion = `CASE WHEN ? > updated_at THEN ? ELSE updated_at + 1 END`
