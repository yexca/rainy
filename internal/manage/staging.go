package manage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/tags"
	"rainy/internal/util"
)

const (
	stagedManifest   = "item.json"
	stagedNewPrefix  = ".new-"
	maxStagedBatch   = 500
	stagedSimilarMax = 5
)

const (
	ConflictKeep = "keep"
	ConflictSkip = "skip"
)

type stagedMeta struct {
	ID        string         `json:"id"`
	Kind      string         `json:"kind"`
	Source    string         `json:"source"`
	Site      string         `json:"site"`
	Title     string         `json:"title"`
	Name      string         `json:"name"`
	File      string         `json:"file"`
	LibraryID int64          `json:"libraryId"`
	Dir       string         `json:"dir"`
	Organize  bool           `json:"organize"`
	CreatedBy string         `json:"createdBy"`
	CreatedAt int64          `json:"createdAt"`
	Details   map[string]any `json:"details"`
}

type StagedItem struct {
	ID        string         `json:"id"`
	Kind      string         `json:"kind"`
	Source    string         `json:"source"`
	Site      string         `json:"site"`
	Title     string         `json:"title"`
	Name      string         `json:"name"`
	Format    string         `json:"format"`
	Size      int64          `json:"size"`
	Duration  float64        `json:"duration"`
	LibraryID int64          `json:"libraryId"`
	Dir       string         `json:"dir"`
	Organize  bool           `json:"organize"`
	CreatedBy string         `json:"createdBy"`
	CreatedAt int64          `json:"createdAt"`
	Tags      TagMap         `json:"tags"`
	HasCover  bool           `json:"hasCover"`
	Target    string         `json:"target"`
	Error     string         `json:"error"`
	Conflict  StagedConflict `json:"conflict"`
}

type StagedConflict struct {
	Exists     bool          `json:"exists"`
	SameSource []StagedMatch `json:"sameSource"`
	Similar    []StagedMatch `json:"similar"`
}

type StagedMatch struct {
	TrackID   string `json:"trackId"`
	LibraryID int64  `json:"libraryId"`
	Path      string `json:"path"`
}

type StagedUpdate struct {
	Tags      TagMap  `json:"tags"`
	LibraryID *int64  `json:"libraryId"`
	Dir       *string `json:"dir"`
	Organize  *bool   `json:"organize"`
}

type StagedImportResult struct {
	Imported []string      `json:"imported"`
	Skipped  []string      `json:"skipped"`
	Errors   []StagedError `json:"errors"`
	Updated  []model.Track `json:"updated"`
	Untagged []string      `json:"untagged"`
}

type StagedError struct {
	ID    string `json:"id"`
	Error string `json:"error"`
}

func (s *Service) review(ctx context.Context, requested *bool) bool {
	if requested != nil {
		return *requested
	}
	return s.settings(ctx).ReviewDownloads
}

// The id becomes part of a path: accept only what util.NewID makes.
func validStagedID(id string) bool {
	if len(id) != util.IDLength {
		return false
	}
	for _, r := range id {
		digit, upper, lower := r >= '0' && r <= '9', r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z'
		if !digit && !upper && !lower {
			return false
		}
	}
	return true
}

func (s *Service) stagedDir(id string) string { return filepath.Join(s.cfg.StagingDir(), id) }

func removeStaleStaging(dir string) {
	stale, _ := filepath.Glob(filepath.Join(dir, stagedNewPrefix+"*"))
	for _, p := range stale {
		if err := os.RemoveAll(p); err != nil {
			slog.Warn("manage: removing a half-written staged download", "name", filepath.Base(p), "err", err)
		}
	}
}

func (s *Service) stageFiles(j *downloadJob, files []staged, res *BatchResult, details func(f *staged) map[string]any) []string {
	root := s.cfg.StagingDir()
	if err := os.MkdirAll(root, 0o755); err != nil {
		for _, f := range files {
			res.fail("", f.name, err)
		}
		return nil
	}
	var ids []string
	for i := range files {
		f := &files[i]
		m := stagedMeta{
			ID: util.NewID(), Kind: j.Kind, Source: j.URL, Site: j.Site, Title: f.title, Name: f.name,
			File: "audio" + strings.ToLower(filepath.Ext(f.name)), LibraryID: j.LibraryID, Dir: j.Dir, Organize: j.Organize,
			CreatedBy: j.CreatedBy, CreatedAt: util.NowMs(), Details: details(f),
		}
		delete(m.Details, "size") // the size at import time is logged
		if err := s.writeStaged(root, f.tmp, m); err != nil {
			res.fail("", f.name, fmt.Errorf("holding the file for review: %w", err))
			continue
		}
		f.tmp = ""
		ids = append(ids, m.ID)
	}
	return ids
}

// The rename comes last: a listed item is complete.
func (s *Service) writeStaged(root, src string, m stagedMeta) error {
	tmp := filepath.Join(root, stagedNewPrefix+m.ID)
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return err
	}
	fail := func(err error) error {
		_ = os.RemoveAll(tmp)
		return err
	}
	if err := moveFile(src, filepath.Join(tmp, m.File)); err != nil {
		return fail(err)
	}
	if err := writeManifest(tmp, m); err != nil {
		return fail(err)
	}
	s.stageMu.Lock()
	defer s.stageMu.Unlock()
	if err := os.Rename(tmp, filepath.Join(root, m.ID)); err != nil {
		return fail(err)
	}
	return nil
}

func writeManifest(dir string, m stagedMeta) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, stagedManifest+".tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, stagedManifest))
}

func (s *Service) readStaged(id string) (stagedMeta, error) {
	var m stagedMeta
	if !validStagedID(id) {
		return m, store.ErrNotFound
	}
	b, err := os.ReadFile(filepath.Join(s.stagedDir(id), stagedManifest))
	if errors.Is(err, fs.ErrNotExist) {
		return m, store.ErrNotFound
	}
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return m, fmt.Errorf("reading staged download %s: %w", id, err)
	}
	if m.ID != id || m.File != filepath.Base(m.File) || !strings.HasPrefix(m.File, "audio") {
		return m, fmt.Errorf("staged download %s has an invalid manifest", id)
	}
	if m.Details == nil {
		m.Details = map[string]any{}
	}
	return m, nil
}

func (s *Service) stagedFile(m stagedMeta) string { return filepath.Join(s.stagedDir(m.ID), m.File) }

func (s *Service) stagedIDs() ([]string, error) {
	entries, err := os.ReadDir(s.cfg.StagingDir())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, e := range entries {
		if e.IsDir() && validStagedID(e.Name()) {
			ids = append(ids, e.Name())
		}
	}
	return ids, nil
}

// No lock: an item appears with one rename and leaves with one removal.
func (s *Service) CountStaged() (int, error) {
	ids, err := s.stagedIDs()
	if err != nil {
		return 0, err
	}
	n := 0
	for _, id := range ids {
		if _, err := os.Stat(filepath.Join(s.stagedDir(id), stagedManifest)); err == nil {
			n++
		}
	}
	return n, nil
}

func (s *Service) ListStaged(ctx context.Context) ([]StagedItem, error) {
	s.stageMu.Lock()
	ids, err := s.stagedIDs()
	var metas []stagedMeta
	for _, id := range ids {
		m, err := s.readStaged(id)
		if err != nil {
			slog.Warn("manage: skipping a staged download", "id", id, "err", err)
			continue
		}
		metas = append(metas, m)
	}
	s.stageMu.Unlock()
	if err != nil {
		return nil, err
	}
	sort.Slice(metas, func(i, j int) bool {
		if metas[i].CreatedAt != metas[j].CreatedAt {
			return metas[i].CreatedAt > metas[j].CreatedAt
		}
		return metas[i].ID < metas[j].ID
	})
	out := make([]StagedItem, 0, len(metas))
	if len(metas) == 0 {
		return out, nil
	}
	sources := make([]string, len(metas))
	for i, m := range metas {
		sources[i] = m.Source
	}
	look, err := s.newDupLookup(ctx, sources)
	if err != nil {
		return nil, err
	}
	libs := s.libs()
	for _, m := range metas {
		out = append(out, s.describeStaged(ctx, libs, look, m))
	}
	return out, nil
}

func (s *Service) GetStaged(ctx context.Context, id string) (*StagedItem, error) {
	m, err := s.readStaged(id)
	if err != nil {
		return nil, err
	}
	look, err := s.newDupLookup(ctx, []string{m.Source})
	if err != nil {
		return nil, err
	}
	it := s.describeStaged(ctx, s.libs(), look, m)
	return &it, nil
}

func (s *Service) describeStaged(ctx context.Context, libs *libraries, look *dupLookup, m stagedMeta) StagedItem {
	it := StagedItem{
		ID: m.ID, Kind: m.Kind, Source: m.Source, Site: m.Site, Title: m.Title, Name: m.Name,
		Format: strings.TrimPrefix(filepath.Ext(m.File), "."), LibraryID: m.LibraryID, Dir: m.Dir, Organize: m.Organize,
		CreatedBy: m.CreatedBy, CreatedAt: m.CreatedAt, Tags: TagMap{},
		Conflict: StagedConflict{SameSource: []StagedMatch{}, Similar: []StagedMatch{}},
	}
	path := s.stagedFile(m)
	if fi, err := os.Stat(path); err == nil {
		it.Size = fi.Size()
	}
	md, err := tags.Read(path, tags.ReadOptions{})
	if err != nil {
		it.Error = "the staged file cannot be read"
		slog.Warn("manage: reading a staged download", "id", m.ID, "err", err)
		return it
	}
	it.Tags = cloneTags(md.Raw)
	delete(it.Tags, "LYRICS")
	it.Duration, it.HasCover = md.Duration, md.HasPicture
	it.Conflict.SameSource = look.sameSource(m.Source)
	it.Conflict.Similar = look.similar(md.Artist, md.Title, md.Duration)

	lib, err := libs.get(ctx, m.LibraryID)
	if err != nil {
		it.Error = errorText(err)
		return it
	}
	targets, err := s.uploadTargets(ctx, m.Dir, m.Organize, []staged{{name: m.Name, tmp: path}})
	if err != nil {
		it.Error = errorText(err)
		return it
	}
	abs, err := libPath(lib.Path, targets[0])
	if err != nil {
		it.Error = errorText(err)
		return it
	}
	it.Target = targets[0]
	it.Conflict.Exists = newNameIndex().taken(abs)
	return it
}

type dupLookup struct {
	byKey   map[string][]dupTrack
	sources map[string][]StagedMatch
}

type dupTrack struct {
	StagedMatch
	duration float64
}

func (s *Service) newDupLookup(ctx context.Context, sources []string) (*dupLookup, error) {
	var rows []struct {
		ID        string  `db:"id"`
		LibraryID int64   `db:"library_id"`
		Path      string  `db:"path"`
		Artist    string  `db:"artist"`
		Title     string  `db:"title"`
		Duration  float64 `db:"duration"`
	}
	if err := s.st.DB().R.SelectContext(ctx, &rows,
		`SELECT id, library_id, path, artist, title, duration FROM tracks WHERE missing = 0`); err != nil {
		return nil, err
	}
	l := &dupLookup{byKey: map[string][]dupTrack{}, sources: map[string][]StagedMatch{}}
	present := make(map[string]StagedMatch, len(rows))
	for _, r := range rows {
		m := StagedMatch{TrackID: r.ID, LibraryID: r.LibraryID, Path: r.Path}
		present[r.ID] = m
		if k := dupKey(r.Artist, r.Title); k != "" {
			l.byKey[k] = append(l.byKey[k], dupTrack{m, r.Duration})
		}
	}
	downloaded, err := s.st.DownloadedTrackIDs(ctx, sources, stagedSimilarMax)
	if err != nil {
		slog.Warn("manage: looking up earlier downloads", "err", err)
	}
	for source, ids := range downloaded {
		for _, id := range ids {
			if m, ok := present[id]; ok {
				l.sources[source] = append(l.sources[source], m)
			}
		}
	}
	return l, nil
}

func dupKey(artist, title string) string {
	title = util.NormalizeSearch(title)
	if title == "" {
		return ""
	}
	return util.NormalizeSearch(artist) + "\x00" + title
}

func (l *dupLookup) similar(artist, title string, duration float64) []StagedMatch {
	out := []StagedMatch{}
	for _, t := range l.byKey[dupKey(artist, title)] {
		if len(out) == stagedSimilarMax {
			break
		}
		if d := t.duration - duration; d <= duplicateTolerance && d >= -duplicateTolerance {
			out = append(out, t.StagedMatch)
		}
	}
	return out
}

func (l *dupLookup) sameSource(source string) []StagedMatch {
	if m := l.sources[source]; len(m) > 0 {
		return m
	}
	return []StagedMatch{}
}

func (s *Service) UpdateStaged(ctx context.Context, id string, req StagedUpdate) (*StagedItem, error) {
	changes, err := normalizeTagMap(req.Tags)
	if err != nil {
		return nil, err
	}
	s.stageMu.Lock()
	m, err := s.readStaged(id)
	if err != nil {
		s.stageMu.Unlock()
		return nil, err
	}
	err = s.updateStagedLocked(ctx, &m, changes, req)
	s.stageMu.Unlock()
	if err != nil {
		return nil, err
	}
	return s.GetStaged(ctx, id)
}

func (s *Service) updateStagedLocked(ctx context.Context, m *stagedMeta, changes TagMap, req StagedUpdate) error {
	moved := false
	if req.LibraryID != nil && *req.LibraryID != m.LibraryID {
		if *req.LibraryID <= 0 {
			return fmt.Errorf("%w: libraryId is required", store.ErrInvalid)
		}
		m.LibraryID, moved = *req.LibraryID, true
	}
	if req.Dir != nil {
		m.Dir, moved = cleanDir(*req.Dir), true
	}
	if moved {
		lib, err := s.libs().get(ctx, m.LibraryID)
		if err != nil {
			return err
		}
		if err := checkDirParts(m.Dir); err != nil {
			return err
		}
		if _, err := libPath(lib.Path, m.Dir); err != nil {
			return err
		}
	}
	if req.Organize != nil {
		m.Organize, moved = *req.Organize, true
	}
	if len(changes) > 0 {
		path := s.stagedFile(*m)
		raw, err := tags.ReadRaw(path)
		if err != nil {
			return fmt.Errorf("reading the tags of the staged file: %w", err)
		}
		if write, _ := tagDiff(raw, changes); len(write) > 0 {
			if err := tags.Write(path, write); err != nil {
				return fmt.Errorf("writing the tags of the staged file: %w", err)
			}
		}
	}
	if moved {
		return writeManifest(s.stagedDir(m.ID), *m)
	}
	return nil
}

func (s *Service) StagedPicture(id string) ([]byte, string, error) {
	m, err := s.readStaged(id)
	if err != nil {
		return nil, "", err
	}
	pic, err := tags.ReadPicture(s.stagedFile(m))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, "", store.ErrNotFound
		}
		return nil, "", err
	}
	if len(pic) == 0 {
		return nil, "", store.ErrNotFound
	}
	return pic, http.DetectContentType(pic), nil
}

func checkStagedIDs(ids []string) error {
	if len(ids) == 0 {
		return fmt.Errorf("%w: choose at least one item", store.ErrInvalid)
	}
	if len(ids) > maxStagedBatch {
		return fmt.Errorf("%w: at most %d items at a time", store.ErrInvalid, maxStagedBatch)
	}
	return nil
}

func (s *Service) ImportStaged(ctx context.Context, u *model.User, ids []string, onConflict string) (*StagedImportResult, error) {
	if err := checkStagedIDs(ids); err != nil {
		return nil, err
	}
	switch onConflict {
	case "":
		onConflict = ConflictKeep
	case ConflictKeep, ConflictSkip:
	default:
		return nil, fmt.Errorf("%w: onConflict must be keep or skip", store.ErrInvalid)
	}
	out := &StagedImportResult{Imported: []string{}, Skipped: []string{}, Errors: []StagedError{}, Updated: []model.Track{}, Untagged: []string{}}

	s.stageMu.Lock()
	defer s.stageMu.Unlock()

	type group struct {
		lib      *model.Library
		dir      string
		organize bool
		metas    []stagedMeta
	}
	var groups []*group
	byKey := map[string]*group{}
	libs := s.libs()
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		m, err := s.readStaged(id)
		if err != nil {
			out.Errors = append(out.Errors, StagedError{ID: id, Error: errorText(notFoundStaged(err))})
			continue
		}
		lib, err := libs.get(ctx, m.LibraryID)
		if err != nil {
			out.Errors = append(out.Errors, StagedError{ID: id, Error: errorText(err)})
			continue
		}
		key := fmt.Sprintf("%d\x00%s\x00%t", m.LibraryID, m.Dir, m.Organize)
		g := byKey[key]
		if g == nil {
			g = &group{lib: lib, dir: m.Dir, organize: m.Organize}
			byKey[key] = g
			groups = append(groups, g)
		}
		g.metas = append(g.metas, m)
	}

	for _, g := range groups {
		files := make([]staged, len(g.metas))
		for i, m := range g.metas {
			files[i] = staged{name: m.Name, tmp: s.stagedFile(m), title: m.Title, skipExisting: onConflict == ConflictSkip}
			if fi, err := os.Stat(files[i].tmp); err == nil {
				files[i].size = fi.Size()
			}
		}
		res := newBatch()
		err := s.place(ctx, u, g.lib, g.dir, g.organize, files, res, "download", func(f *staged) map[string]any {
			for i := range files {
				if &files[i] == f {
					d := map[string]any{}
					for k, v := range g.metas[i].Details {
						d[k] = v
					}
					d["size"], d["reviewed"] = f.size, true
					return d
				}
			}
			return map[string]any{"size": f.size, "reviewed": true}
		})
		for i, m := range g.metas {
			f := files[i]
			switch {
			case f.tmp == "":
				out.Imported = append(out.Imported, m.ID)
				if rmErr := os.RemoveAll(s.stagedDir(m.ID)); rmErr != nil {
					slog.Warn("manage: removing an imported staged download", "id", m.ID, "err", rmErr)
				}
			case errors.Is(f.err, errExists) && f.skipExisting:
				out.Skipped = append(out.Skipped, m.ID)
			case f.err != nil:
				out.Errors = append(out.Errors, StagedError{ID: m.ID, Error: errorText(f.err)})
			case err != nil:
				out.Errors = append(out.Errors, StagedError{ID: m.ID, Error: errorText(err)})
			default:
				out.Errors = append(out.Errors, StagedError{ID: m.ID, Error: "the file could not be imported"})
			}
		}
		out.Updated = append(out.Updated, res.Updated...)
		out.Untagged = append(out.Untagged, res.Untagged...)
	}
	return out, nil
}

func notFoundStaged(err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return errors.New("this item is no longer waiting for review")
	}
	return err
}

func (s *Service) DiscardStaged(ids []string) (int, error) {
	if err := checkStagedIDs(ids); err != nil {
		return 0, err
	}
	s.stageMu.Lock()
	defer s.stageMu.Unlock()
	n := 0
	for _, id := range ids {
		if !validStagedID(id) {
			continue
		}
		dir := s.stagedDir(id)
		if _, err := os.Stat(dir); err != nil {
			continue
		}
		if err := os.RemoveAll(dir); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
