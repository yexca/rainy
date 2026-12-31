package manage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"rainy/internal/artwork"
	"rainy/internal/model"
	"rainy/internal/store"
	"rainy/internal/tags"
	"rainy/internal/util"
	"rainy/internal/ytdlp"
)

type Downloader interface {
	Ready(ctx context.Context) error
	Download(ctx context.Context, req ytdlp.Request, progress func(ytdlp.Progress)) ([]ytdlp.Item, error)
}

func (s *Service) SetDownloader(d Downloader) { s.downloader = d }

const (
	downloadWorkers       = 2
	maxPendingDownloads   = 20
	keepFinishedDownloads = 200
	downloadTimeout       = 3 * time.Hour
	maxThumbnailBytes     = 20 << 20
)

const (
	JobQueued    = "queued"
	JobRunning   = "running"
	JobImporting = "importing"
	JobDone      = "done"
	JobError     = "error"
	JobCanceled  = "canceled"
)

type DownloadRequest struct {
	URL       string `json:"url"`
	LibraryID int64  `json:"libraryId"`
	Dir       string `json:"dir"`
	Organize  *bool  `json:"organize"`
	Review    *bool  `json:"review"`
	Format    string `json:"format"`
	Playlist  bool   `json:"playlist"`
}

const (
	JobKindLink   = "link"
	JobKindOnline = "online"
)

type DownloadJob struct {
	ID            string      `json:"id"`
	Kind          string      `json:"kind"`
	URL           string      `json:"url"`
	Site          string      `json:"site"`
	Title         string      `json:"title"`
	Status        string      `json:"status"`
	Phase         string      `json:"phase"`
	Progress      float64     `json:"progress"`
	Item          int         `json:"item"`
	Items         int         `json:"items"`
	Speed         float64     `json:"speed"`
	ETA           int         `json:"eta"`
	Error         string      `json:"error"`
	LibraryID     int64       `json:"libraryId"`
	Dir           string      `json:"dir"`
	Organize      bool        `json:"organize"`
	Review        bool        `json:"review"`
	Format        string      `json:"format"`
	Playlist      bool        `json:"playlist"`
	NeedsPlaylist bool        `json:"needsPlaylist"`
	TrackIDs      []string    `json:"trackIds"`
	Untagged      []string    `json:"untagged"`
	StagedIDs     []string    `json:"stagedIds"`
	Errors        []ItemError `json:"errors"`
	CreatedBy     string      `json:"createdBy"`
	CreatedAt     int64       `json:"createdAt"`
	StartedAt     int64       `json:"startedAt"`
	FinishedAt    int64       `json:"finishedAt"`
	Online        *OnlineJob  `json:"online"`
}

func (j DownloadJob) active() bool {
	return j.Status == JobQueued || j.Status == JobRunning || j.Status == JobImporting
}

type downloadJob struct {
	DownloadJob // guarded by downloads.mu
	target      ytdlp.Target
	user        *model.User
	lib         *model.Library
	ctx         context.Context
	cancel      context.CancelFunc
}

type downloads struct {
	mu          sync.Mutex
	jobs        []*downloadJob // oldest first
	slots       chan struct{}
	onlineSlots chan struct{}
	ctx         context.Context
	cancel      context.CancelFunc
	wg          sync.WaitGroup
}

func newDownloads() *downloads {
	ctx, cancel := context.WithCancel(context.Background())
	return &downloads{
		slots: make(chan struct{}, downloadWorkers), onlineSlots: make(chan struct{}, onlineWorkers),
		ctx: ctx, cancel: cancel,
	}
}

func (s *Service) CloseDownloads() {
	s.dls.cancel()
	s.dls.wg.Wait()
}

func (s *Service) StartDownload(ctx context.Context, u *model.User, req DownloadRequest) (*DownloadJob, error) {
	if s.downloader == nil {
		return nil, fmt.Errorf("downloads are not available: %w", errors.ErrUnsupported)
	}
	target, err := ytdlp.ParseURL(req.URL)
	if err != nil {
		return nil, fromYtdlp(err)
	}
	if req.Format == "" {
		req.Format = ytdlp.FormatBest
	}
	if !ytdlp.ValidFormat(req.Format) {
		return nil, fmt.Errorf("%w: format must be best, m4a, mp3 or opus", store.ErrInvalid)
	}
	if req.LibraryID <= 0 {
		return nil, fmt.Errorf("%w: libraryId is required", store.ErrInvalid)
	}
	lib, err := s.libs().get(ctx, req.LibraryID)
	if err != nil {
		return nil, err
	}
	baseDir := cleanDir(req.Dir)
	if err := checkDirParts(baseDir); err != nil {
		return nil, err
	}
	if _, err := libPath(lib.Path, baseDir); err != nil {
		return nil, err
	}
	if err := s.downloader.Ready(ctx); err != nil {
		return nil, fromYtdlp(err)
	}

	jctx, cancel := context.WithTimeout(s.dls.ctx, downloadTimeout)
	j := &downloadJob{
		DownloadJob: DownloadJob{
			ID: util.NewID(), Kind: JobKindLink, URL: target.URL, Site: target.Site, Status: JobQueued, Progress: 0, ETA: -1,
			LibraryID: lib.ID, Dir: baseDir, Organize: s.organize(ctx, req.Organize), Review: s.review(ctx, req.Review),
			Format: req.Format, Playlist: req.Playlist, TrackIDs: []string{}, Untagged: []string{}, StagedIDs: []string{},
			Errors: []ItemError{}, CreatedBy: u.Username, CreatedAt: util.NowMs(),
		},
		target: target, user: u, lib: lib, ctx: jctx, cancel: cancel,
	}
	s.dls.mu.Lock()
	pending := s.pendingLocked(JobKindLink)
	if pending >= maxPendingDownloads {
		s.dls.mu.Unlock()
		cancel()
		return nil, fmt.Errorf("%w: %d downloads are already waiting; try again when some have finished", store.ErrConflict, pending)
	}
	s.dls.jobs = append(s.dls.jobs, j)
	s.pruneDownloadsLocked()
	snap := j.DownloadJob
	s.dls.wg.Add(1)
	s.dls.mu.Unlock()
	go s.runDownload(j)
	return &snap, nil
}

func (s *Service) pendingLocked(kind string) int {
	n := 0
	for _, o := range s.dls.jobs {
		if o.Kind == kind && o.active() {
			n++
		}
	}
	return n
}

func fromYtdlp(err error) error {
	msg := err.Error()
	for _, e := range []error{ytdlp.ErrInvalid, ytdlp.ErrUpstream} {
		msg = strings.TrimPrefix(msg, e.Error()+": ")
	}
	switch {
	case errors.Is(err, ytdlp.ErrInvalid):
		return fmt.Errorf("%w: %s", store.ErrInvalid, msg)
	case errors.Is(err, ytdlp.ErrNotInstalled):
		return fmt.Errorf("%w: yt-dlp is not installed yet; an administrator can install it in Settings → yt-dlp", store.ErrConflict)
	case errors.Is(err, ytdlp.ErrNoFFmpeg):
		return fmt.Errorf("%w: %s", store.ErrConflict, ytdlp.ErrNoFFmpeg.Error())
	case strings.HasPrefix(msg, "yt-dlp cannot run"):
		// The cause names the binary's host path, so it stays in the log.
		slog.Warn("manage: yt-dlp cannot run", "err", err)
		return fmt.Errorf("%w: yt-dlp cannot run on this server; an administrator can check it in Settings → yt-dlp", store.ErrConflict)
	case errors.Is(err, ytdlp.ErrUpstream):
		return errors.New(msg)
	}
	return err
}

func (s *Service) DownloadJobs() []DownloadJob {
	s.dls.mu.Lock()
	defer s.dls.mu.Unlock()
	out := make([]DownloadJob, 0, len(s.dls.jobs))
	for i := len(s.dls.jobs) - 1; i >= 0; i-- {
		d := s.dls.jobs[i].DownloadJob
		d.TrackIDs = append([]string{}, d.TrackIDs...)
		d.Untagged = append([]string{}, d.Untagged...)
		d.StagedIDs = append([]string{}, d.StagedIDs...)
		d.Errors = append([]ItemError{}, d.Errors...)
		if d.Online != nil {
			o := *d.Online
			d.Online = &o
		}
		out = append(out, d)
	}
	return out
}

func (s *Service) RemoveDownload(id string) error {
	s.dls.mu.Lock()
	defer s.dls.mu.Unlock()
	for i, j := range s.dls.jobs {
		if j.ID != id {
			continue
		}
		if j.active() {
			j.cancel()
		} else {
			s.dls.jobs = append(s.dls.jobs[:i], s.dls.jobs[i+1:]...)
		}
		return nil
	}
	return store.ErrNotFound
}

func (s *Service) pruneDownloadsLocked() {
	finished := 0
	for _, j := range s.dls.jobs {
		if !j.active() {
			finished++
		}
	}
	keep := s.dls.jobs[:0]
	for _, j := range s.dls.jobs {
		if !j.active() && finished > keepFinishedDownloads {
			finished--
			continue
		}
		keep = append(keep, j)
	}
	s.dls.jobs = keep
}

func (s *Service) updateJob(j *downloadJob, fn func(d *DownloadJob)) {
	s.dls.mu.Lock()
	defer s.dls.mu.Unlock()
	fn(&j.DownloadJob)
}

func (s *Service) finishJob(j *downloadJob, status, msg string) {
	s.updateJob(j, func(d *DownloadJob) {
		d.Status, d.Error, d.Phase, d.Speed, d.ETA = status, msg, "", 0, -1
		d.FinishedAt = util.NowMs()
		if status == JobDone {
			d.Progress = 1
		}
	})
	s.dls.mu.Lock()
	s.pruneDownloadsLocked()
	s.dls.mu.Unlock()
}

func applyProgress(d *DownloadJob, p ytdlp.Progress) {
	d.Phase, d.Item, d.Items, d.Speed, d.ETA = p.Phase, p.Item, p.Items, p.Speed, p.ETA
	if p.Title != "" && (d.Title == "" || d.Playlist) {
		d.Title = p.Title
	}
	frac := p.Fraction
	if frac < 0 {
		d.Progress = -1
		return
	}
	if p.Items > 0 && p.Item > 0 {
		frac = (float64(p.Item-1) + frac) / float64(p.Items)
	}
	d.Progress = min(max(frac, 0), 1)
}

func (s *Service) runDownload(j *downloadJob) {
	defer s.dls.wg.Done()
	defer j.cancel()
	select {
	case s.dls.slots <- struct{}{}:
		defer func() { <-s.dls.slots }()
	case <-j.ctx.Done():
		s.finishJob(j, JobCanceled, "")
		return
	}
	if j.ctx.Err() != nil {
		s.finishJob(j, JobCanceled, "")
		return
	}
	if !s.settings(j.ctx).YtdlpEnabled {
		s.finishJob(j, JobError, "downloads from links were turned off by an administrator")
		return
	}
	s.updateJob(j, func(d *DownloadJob) {
		d.Status, d.Phase, d.StartedAt = JobRunning, ytdlp.PhaseDownloading, util.NowMs()
	})
	dir := filepath.Join(s.cfg.TmpDir(), "ytdlp-job-"+j.ID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		s.finishJob(j, JobError, errorText(err))
		return
	}
	defer func() { _ = os.RemoveAll(dir) }()

	items, dlErr := s.downloader.Download(j.ctx, ytdlp.Request{Target: j.target, Format: j.Format, Playlist: j.Playlist, Dir: dir},
		func(p ytdlp.Progress) { s.updateJob(j, func(d *DownloadJob) { applyProgress(d, p) }) })
	if j.ctx.Err() != nil {
		msg := ""
		if errors.Is(j.ctx.Err(), context.DeadlineExceeded) {
			msg = "the download took too long and was stopped"
		}
		s.finishJob(j, JobCanceled, msg)
		return
	}
	if len(items) == 0 {
		if dlErr == nil {
			dlErr = errors.New("nothing was downloaded")
		}
		if errors.Is(dlErr, ytdlp.ErrPlaylist) {
			s.updateJob(j, func(d *DownloadJob) { d.NeedsPlaylist = true })
		}
		s.finishJob(j, JobError, errorText(fromYtdlp(dlErr)))
		return
	}
	if len(items) == 1 && !j.Playlist {
		s.updateJob(j, func(d *DownloadJob) { d.Title = items[0].Title })
	}
	s.updateJob(j, func(d *DownloadJob) { d.Status, d.Phase, d.Progress, d.Speed, d.ETA = JobImporting, "", 1, 0, -1 })

	res := newBatch()
	files := prepareDownloads(items, j.Playlist, res)
	source := j.URL
	ids, stagedIDs, placeErr := s.importOrStage(j, files, res, func(f *staged) map[string]any {
		d := map[string]any{"source": source, "size": f.size}
		if f.title != "" {
			d["title"] = f.title
		}
		return d
	})
	var msgs []string
	if placeErr != nil {
		msgs = append(msgs, errorText(placeErr))
	}
	if dlErr != nil {
		msgs = append(msgs, errorText(fromYtdlp(dlErr)))
	}
	status := JobDone
	if len(ids) == 0 && len(stagedIDs) == 0 {
		status = JobError
		if len(msgs) == 0 && len(res.Errors) > 0 {
			msgs = append(msgs, res.Errors[0].Error)
		}
	}
	s.updateJob(j, func(d *DownloadJob) {
		d.TrackIDs, d.Untagged, d.StagedIDs, d.Errors = ids, append([]string{}, res.Untagged...), stagedIDs, res.Errors
	})
	s.finishJob(j, status, strings.Join(msgs, "; "))
}

func (s *Service) importOrStage(j *downloadJob, files []staged, res *BatchResult, details func(f *staged) map[string]any) ([]string, []string, error) {
	if j.Review {
		return []string{}, nonNilIDs(s.stageFiles(j, files, res, details)), nil
	}
	err := s.place(j.ctx, j.user, j.lib, j.Dir, j.Organize, files, res, "download", details)
	ids := make([]string, 0, len(res.Updated))
	for _, t := range res.Updated {
		ids = append(ids, t.ID)
	}
	return ids, []string{}, err
}

func nonNilIDs(ids []string) []string {
	if ids == nil {
		return []string{}
	}
	return ids
}

func prepareDownloads(items []ytdlp.Item, playlist bool, res *BatchResult) []staged {
	files := make([]staged, 0, len(items))
	for _, it := range items {
		name := downloadName(it, playlist)
		if t := it.Tags(); len(t) > 0 {
			if err := tags.Write(it.Path, t); err != nil {
				slog.Warn("manage: writing tags of a download", "name", name, "err", err)
			}
		}
		if it.Thumbnail != "" {
			if img, err := squareCover(it.Thumbnail); err != nil {
				slog.Warn("manage: preparing the cover of a download", "name", name, "err", err)
			} else if err := tags.WritePicture(it.Path, img); err != nil {
				slog.Warn("manage: embedding the cover of a download", "name", name, "err", err)
			}
		}
		if _, err := tags.Read(it.Path, tags.ReadOptions{}); err != nil && !errors.Is(err, errors.ErrUnsupported) {
			res.fail("", name, itemError{"not a valid audio file"})
			continue
		}
		fi, err := os.Stat(it.Path)
		if err != nil {
			res.fail("", name, err)
			continue
		}
		files = append(files, staged{name: name, tmp: it.Path, size: fi.Size(), title: it.Title})
	}
	return files
}

func downloadName(it ytdlp.Item, playlist bool) string {
	ext := strings.ToLower(filepath.Ext(it.Path))
	title := util.FirstNonEmpty(it.Title, it.ID, "download")
	if playlist && it.PlaylistIndex > 0 {
		title = fmt.Sprintf("%02d %s", it.PlaylistIndex, title)
	}
	base := sanitizeComponent(title, maxComponent-len(ext))
	if base == "" {
		base = "download"
	}
	name := base + ext
	if playlist && it.PlaylistTitle != "" {
		if dir := sanitizeComponent(it.PlaylistTitle, maxComponent); dir != "" {
			name = dir + "/" + name
		}
	}
	return name
}

func squareCover(p string) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxThumbnailBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxThumbnailBytes {
		return nil, errors.New("thumbnail is too large")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxCoverPixels {
		return nil, fmt.Errorf("unsupported thumbnail size %dx%d", cfg.Width, cfg.Height)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	side := min(b.Dx(), b.Dy())
	if side <= 0 {
		return nil, errors.New("empty thumbnail")
	}
	if si, ok := img.(interface {
		SubImage(image.Rectangle) image.Image
	}); ok && b.Dx() != b.Dy() {
		x, y := b.Min.X+(b.Dx()-side)/2, b.Min.Y+(b.Dy()-side)/2
		img = si.SubImage(image.Rect(x, y, x+side, y+side))
	}
	return artwork.EncodeJPEG(fit(img, coverTargetDim), coverQuality)
}
