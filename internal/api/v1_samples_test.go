package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	goflag "flag"
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/cryptotest"
	"testing/synctest"
	"time"

	"github.com/go-chi/chi/v5"

	"rainy/internal/app"
	"rainy/internal/events"
	"rainy/internal/loudness"
	"rainy/internal/model"
	"rainy/internal/scrobble"
	"rainy/internal/store"
	"rainy/internal/transcode"
	"rainy/internal/util"
)

var updateSamples = goflag.Bool("update", false, "write the samples of v1 again")

const (
	samplesDir   = "testdata/v1"
	requestsFile = "requests.json"

	sampleAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:140.0) Gecko/20100101 Firefox/140.0"
)

// sampler makes requests to v1 and keeps them with their answers.
type sampler struct {
	t     *testing.T
	h     http.Handler
	token string

	requests []sampleRequest
	answers  map[string][]byte
	called   map[string]bool // "GET /albums/{id}"
	secrets  []string        // pairs of a value and what the samples show for it
}

// sampleRequest is an entry of requests.json.
type sampleRequest struct {
	Request     string          `json:"request"`
	Body        json.RawMessage `json:"body,omitempty"`
	Status      int             `json:"status"`
	Answer      string          `json:"answer,omitempty"`
	ContentType string          `json:"contentType,omitempty"`
}

// call makes a request and keeps the answer as name, "" for an answer that is no JSON. The answers in shuffled are lists
// (or fields with one) whose order is chance; the sample has them by id.
func (s *sampler) call(name, method, target string, body any, status int, shuffled ...string) *httptest.ResponseRecorder {
	s.t.Helper()
	return s.keep(name, nativeRequest(s.t, method, v1Prefix+target, s.token, body), body, status, shuffled...)
}

func (s *sampler) keep(name string, r *http.Request, body any, status int, shuffled ...string) *httptest.ResponseRecorder {
	s.t.Helper()
	rec := httptest.NewRecorder()
	s.serve(rec, r)
	s.add(name, r, body, rec, status, shuffled...)
	return rec
}

func (s *sampler) serve(w http.ResponseWriter, r *http.Request) {
	// New ids and tokens depend on the request alone, so another request does not change the samples after it.
	seed := fnv.New64a()
	_, _ = io.WriteString(seed, r.Method+" "+r.URL.String())
	cryptotest.SetGlobalRandom(s.t, seed.Sum64())
	s.h.ServeHTTP(w, r)
}

func (s *sampler) add(name string, r *http.Request, body any, rec *httptest.ResponseRecorder, status int, shuffled ...string) {
	s.t.Helper()
	request := r.Method + " /api" + r.URL.String()
	if rec.Code != status {
		s.t.Fatalf("%s: status %d, want %d: %s", request, rec.Code, status, rec.Body)
	}
	route := chi.NewRouteContext()
	if routes, ok := s.h.(chi.Routes); !ok || !routes.Match(route, r.Method, r.URL.Path) {
		s.t.Fatalf("%s: no such route", request)
	}
	s.called[r.Method+" "+strings.TrimPrefix(route.RoutePattern(), v1Prefix)] = true

	kind := rec.Header().Get("Content-Type")
	isJSON := strings.HasPrefix(kind, "application/json")
	entry := sampleRequest{Request: request, Status: status}
	if body != nil {
		sent, err := json.Marshal(body)
		s.must(err)
		entry.Body = sent
	}
	switch {
	case isJSON != (strings.HasSuffix(name, ".json")):
		s.t.Fatalf("%s: the answer has the type %q, but the sample is %q", request, kind, name)
	case !isJSON:
		entry.ContentType = kind
	}
	if entry.Answer = name; name != "" {
		if _, taken := s.answers[name]; taken {
			s.t.Fatalf("%s: there is a %s already", request, name)
		}
		answer := rec.Body.Bytes()
		if isJSON {
			answer = s.pretty(answer, shuffled)
		}
		s.answers[name] = answer
	}
	s.requests = append(s.requests, entry)
}

func (s *sampler) pretty(raw []byte, shuffled []string) []byte {
	s.t.Helper()
	for _, field := range shuffled {
		list := json.RawMessage(raw)
		if field != "" {
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(raw, &fields); err != nil {
				s.t.Fatal(err)
			}
			list = fields[field]
		}
		raw = bytes.Replace(raw, list, s.byID(list), 1)
	}
	var out bytes.Buffer
	if err := json.Indent(&out, bytes.TrimSpace(raw), "", "  "); err != nil {
		s.t.Fatal(err)
	}
	return append(out.Bytes(), '\n')
}

func (s *sampler) byID(list json.RawMessage) json.RawMessage {
	s.t.Helper()
	var items []json.RawMessage
	if err := json.Unmarshal(list, &items); err != nil {
		s.t.Fatal(err)
	}
	id := func(item json.RawMessage) string {
		var v struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(item, &v); err != nil || v.ID == "" {
			s.t.Fatalf("an item without an id: %s", item)
		}
		return v.ID
	}
	slices.SortFunc(items, func(a, b json.RawMessage) int { return strings.Compare(id(a), id(b)) })
	sorted, err := json.Marshal(items)
	if err != nil {
		s.t.Fatal(err)
	}
	return sorted
}

// secret shows the string at field of a JSON answer as example.
func (s *sampler) secret(rec *httptest.ResponseRecorder, field, example string) string {
	s.t.Helper()
	var fields map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &fields); err != nil {
		s.t.Fatal(err)
	}
	value, _ := fields[field].(string)
	if value == "" {
		s.t.Fatalf("no %s in %s", field, rec.Body)
	}
	s.secrets = append(s.secrets, value, example)
	return value
}

func (s *sampler) files() map[string][]byte {
	s.t.Helper()
	var list bytes.Buffer
	enc := json.NewEncoder(&list)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(s.requests); err != nil {
		s.t.Fatal(err)
	}
	files := maps.Clone(s.answers)
	files[requestsFile] = list.Bytes()
	hide := strings.NewReplacer(s.secrets...)
	for name, content := range files {
		files[name] = []byte(hide.Replace(string(content)))
	}
	return files
}

// Apps decode these answers in their own tests, so the samples show what every endpoint of v1 takes and answers, and
// this test fails when an answer changes: docs/architecture/native-api.md#samples.
func TestV1Samples(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		time.Sleep(time.Until(sampleNow))
		s := &sampler{t: t, answers: map[string][]byte{}, called: map[string]bool{}}
		s.newServer()
		s.demoServer()
		l := s.library()
		s.signIn(l)
		s.browse(l)
		s.play(l)
		s.playlists(l)
		s.radios(l)
		s.scrobbling(l)
		s.account(l)
		for _, e := range v1Declared(t) {
			if name := e.method + " " + e.path; !s.called[name] {
				t.Errorf("%s has no sample: add a request to this test", name)
			}
		}
		if !t.Failed() {
			compareSamples(t, s.files())
		}
	})
}

func compareSamples(t *testing.T, files map[string][]byte) {
	t.Helper()
	const again = "Run go test ./internal/api -run TestV1Samples -update and look at the difference."
	stored, err := os.ReadDir(samplesDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	for _, f := range stored {
		if _, ok := files[f.Name()]; ok {
			continue
		}
		if !*updateSamples {
			t.Errorf("%s is the answer to no request. %s", f.Name(), again)
		} else if err := os.Remove(filepath.Join(samplesDir, f.Name())); err != nil {
			t.Fatal(err)
		}
	}
	if *updateSamples {
		if err := os.MkdirAll(samplesDir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		file := filepath.Join(samplesDir, name)
		if *updateSamples {
			if err := os.WriteFile(file, files[name], 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		before, err := os.ReadFile(file)
		if err != nil {
			t.Errorf("%v. %s", err, again)
			continue
		}
		for _, p := range sampleProblems(before, files[name]) {
			t.Errorf("%s: %s", name, p)
		}
		if !t.Failed() && !bytes.Equal(withoutCR(before), files[name]) {
			t.Errorf("%s changed. %s", name, again)
		}
	}
}

func withoutCR(b []byte) []byte { return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")) }

// sampleProblems names what an app that knows the sample from before would miss in an answer.
func sampleProblems(before, now []byte) []string {
	var old, cur any
	if json.Unmarshal(before, &old) != nil || json.Unmarshal(now, &cur) != nil {
		return nil
	}
	had, has := map[string]bool{}, map[string]bool{}
	sampleFields("", old, had)
	sampleFields("", cur, has)
	var problems []string
	for _, f := range slices.Sorted(maps.Keys(had)) {
		if !has[f] {
			problems = append(problems, fmt.Sprintf("%q is gone or has another type. v1 only grows: bring it back, or wait for /api/v2.", f))
		}
	}
	return problems
}

// sampleFields collects the fields in v with their types, such as "items[].title string".
func sampleFields(at string, v any, into map[string]bool) {
	switch v := v.(type) {
	case map[string]any:
		into[at+" object"] = true
		for k, field := range v {
			sampleFields(strings.TrimPrefix(at+"."+k, "."), field, into)
		}
	case []any:
		into[at+" list"] = true
		for _, item := range v {
			sampleFields(at+"[]", item, into)
		}
	case nil:
		into[at+" null"] = true
	default:
		into[fmt.Sprintf("%s %T", at, v)] = true
	}
}

func TestSampleProblems(t *testing.T) {
	const before = `{"items":[{"id":"a","year":2020,"starredAt":null},{"id":"b","year":2021,"starredAt":1}],"total":2}`
	for _, c := range []struct {
		name, now string
		want      []string
	}{
		{"same", before, nil},
		{"a new field and other values", `{"items":[{"id":"c","year":1,"starredAt":2,"new":1},{"id":"b","year":2021,"starredAt":null}],"total":9}`, nil},
		{"removed", `{"items":[{"id":"a","starredAt":null},{"id":"b","starredAt":1}],"total":2}`, []string{"items[].year float64"}},
		{"another type", `{"items":[{"id":"a","year":"2020","starredAt":null},{"id":"b","year":"","starredAt":1}],"total":2}`, []string{"items[].year float64"}},
		{"no longer null", `{"items":[{"id":"a","year":2020,"starredAt":0},{"id":"b","year":2021,"starredAt":1}],"total":2}`, []string{"items[].starredAt null"}},
	} {
		got := sampleProblems([]byte(before), []byte(c.now))
		if len(got) != len(c.want) {
			t.Errorf("%s: %q", c.name, got)
			continue
		}
		for i, want := range c.want {
			if !strings.HasPrefix(got[i], fmt.Sprintf("%q is gone", want)) {
				t.Errorf("%s: %q, want %q", c.name, got[i], want)
			}
		}
	}
}

// ------------------------------------------------------------------------------- the server of the samples

// A Monday, so the week of the weekly mix starts on it.
var sampleNow = time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)

func daysAgo(n int) int64 { return sampleNow.AddDate(0, 0, -n).UnixMilli() }

type sampleLibrary struct {
	app             *app.App
	music           string
	admin, listener *model.User
	adminToken      string

	rainyDays, northernEcho     string // artists
	blueSkies, hits, talk       string // albums
	rain, umbrella, tone, talk1 string // tracks
}

func (s *sampler) must(err error) {
	s.t.Helper()
	if err != nil {
		s.t.Fatal(err)
	}
}

func (s *sampler) newApp() (*app.App, string) {
	cryptotest.SetGlobalRandom(s.t, 1)
	a, music := newNativeApp(s.t)
	a.ServerID = "example-server"
	// Whether ffmpeg is there must not depend on the machine. Nothing here runs it.
	exe, err := os.Executable()
	s.must(err)
	a.Transcoder = transcode.New(exe)
	a.Loudness = loudness.New(loudness.Options{Store: a.Store, Transcoder: a.Transcoder})
	a.Scrobble.Close()
	a.Scrobble = scrobble.New(scrobble.Options{Store: a.Store, Cipher: sampleCipher{}, Settings: a.Settings, NoWorker: true,
		Client:    &http.Client{Transport: scrobbleServices{}},
		LastfmAPI: "https://lastfm.example.com/2.0/", LastfmAuthURL: "https://lastfm.example.com/api/auth",
		ListenBrainzAPI: "https://listenbrainz.example.com"})
	s.h = New(a).Routes()
	s.token = ""
	return a, music
}

type sampleCipher struct{}

func (sampleCipher) Encrypt(s string) (string, error) { return "sealed " + s, nil }
func (sampleCipher) Decrypt(s string) (string, error) { return strings.TrimPrefix(s, "sealed "), nil }

// scrobbleServices answers as Last.fm and ListenBrainz do when an account is linked.
type scrobbleServices struct{}

func (scrobbleServices) RoundTrip(r *http.Request) (*http.Response, error) {
	body := `{"session":{"name":"listener","key":"example-key"}}`
	if strings.HasPrefix(r.URL.Host, "listenbrainz.") {
		body = `{"code":200,"valid":true,"user_name":"listener"}`
	}
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}},
		Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

func (s *sampler) library() *sampleLibrary {
	t, ctx := s.t, s.t.Context()
	a, music := s.newApp()
	l := &sampleLibrary{app: a, music: music,
		rainyDays: util.ArtistID("The Rainy Days"), northernEcho: util.ArtistID("Northern Echo"),
		blueSkies: util.AlbumID("The Rainy Days", "Blue Skies"), hits: util.AlbumID("Various Artists", "Hits"),
		talk: util.AlbumID("Weather Talk", "Weather Talk"),
		rain: "track-rain-one", umbrella: "track-umbrella", tone: "track-tone", talk1: "track-talk-1"}

	s.must(a.Store.CreateLibrary(ctx, &model.Library{Name: "talks", Path: s.t.TempDir()}))
	user := func(u model.User) *model.User {
		u.ID = "user-" + u.Username
		s.must(a.Auth.CreateUser(ctx, &u, "example-password"))
		return &u
	}
	l.admin = user(model.User{Username: "admin", IsAdmin: true, CanManage: true, CanDownload: true})
	l.listener = user(model.User{Username: "listener", DisplayName: "Listener", Email: "listener@example.com", CanDownload: true})
	guest := user(model.User{Username: "guest", RestrictLibraries: true, LibraryIDs: []int64{2},
		LibraryFolders: []model.LibraryFolder{{LibraryID: 1, Path: "Sine Wave"}}})
	var err error
	l.adminToken, err = a.Auth.CreateSession(ctx, l.admin.ID, sampleAgent, "192.0.2.1")
	s.must(err)

	refs := func(names ...string) []model.ArtistRef {
		out := make([]model.ArtistRef, len(names))
		for i, n := range names {
			out[i] = model.ArtistRef{ID: util.ArtistID(n), Name: n}
		}
		return out
	}
	tracks := []model.Track{
		{ // Every field has a value.
			ID: l.rain, Path: "The Rainy Days/Blue Skies/CD1/01 Rain One.flac", Title: "Rain One", Album: "Blue Skies",
			Artist: "The Rainy Days feat. Guest Singer", Artists: refs("The Rainy Days", "Guest Singer"), AlbumArtist: "The Rainy Days",
			TrackNumber: 1, TrackTotal: 2, DiscNumber: 1, DiscTotal: 2, DiscSubtitle: "Morning", Year: 2020, Date: "2020-05-01",
			OriginalYear: 2019, Genre: "Pop; Indie", Composer: "Ann Example", Comment: "First take", HasLrc: true, BPM: 120,
			Duration: 185.4, Bitrate: 1411, SampleRate: 48000, BitDepth: 24, Channels: 2, Codec: "FLAC",
			RGTrackGain: new(-6.5), RGTrackPeak: new(0.98), RGAlbumGain: new(-5.9), RGAlbumPeak: new(0.99),
			MbzTrackID: "11111111-1111-4111-8111-111111111111", MbzAlbumID: "22222222-2222-4222-8222-222222222222",
			MbzArtistID: "33333333-3333-4333-8333-333333333333", MbzAlbumArtistID: "33333333-3333-4333-8333-333333333333",
			SortTitle: "Rain One", SortAlbum: "Blue Skies", SortArtist: "Rainy Days, The", SortAlbumArtist: "Rainy Days, The",
			CreatedAt: daysAgo(3),
		},
		{ID: l.umbrella, Path: "The Rainy Days/Blue Skies/CD2/01 Umbrella (Instrumental).mp3", Title: "Umbrella (Instrumental)",
			Album: "Blue Skies", Artist: "The Rainy Days", TrackNumber: 1, DiscNumber: 2, DiscTotal: 2, DiscSubtitle: "Evening",
			Year: 2020, Date: "2020-05-01", Genre: "Pop", Duration: 200, Bitrate: 320, SampleRate: 44100, Channels: 2, Codec: "MPEG",
			CreatedAt: daysAgo(3)},
		{ID: l.tone, Path: "Sine Wave/Tones/01 Tone.wav", Title: "Tone", Album: "Tones", Artist: "Sine Wave", TrackNumber: 1,
			DiscNumber: 1, Year: 2019, Date: "2019", Genre: "Electronic", HasLrc: true, Duration: 3, Bitrate: 352, SampleRate: 22050,
			BitDepth: 16, Channels: 1, Codec: "PCM", CreatedAt: daysAgo(200)},
		{ID: "track-echo", Path: "Northern Echo/Fjord/01 Echo.mp3", Title: "Echo", Album: "Fjord", Artist: "Northern Echo",
			TrackNumber: 1, DiscNumber: 1, Year: 2021, Date: "2021-11", Genre: "Indie", Duration: 240, Bitrate: 256, SampleRate: 44100,
			Channels: 2, Codec: "MPEG", CreatedAt: daysAgo(100)},
		{ID: "track-snow", Path: "Northern Echo/Fjord/02 Snow.mp3", Title: "Snow", Album: "Fjord", Artist: "Northern Echo",
			TrackNumber: 2, DiscNumber: 1, Year: 2021, Date: "2021-11", Genre: "Indie", Duration: 210, Bitrate: 256, SampleRate: 44100,
			Channels: 2, Codec: "MPEG", CreatedAt: daysAgo(100)},
		{ID: "track-feature", Path: "Various Artists/Hits/01 Feature.mp3", Title: "Feature", Album: "Hits", Artist: "The Rainy Days",
			AlbumArtist: "Various Artists", TrackNumber: 1, DiscNumber: 1, Year: 2024, Date: "2024-03-08", Genre: "Pop",
			Compilation: true, Duration: 180, Bitrate: 320, SampleRate: 44100, Channels: 2, Codec: "MPEG", CreatedAt: daysAgo(90)},
		{ID: "track-guest", Path: "Various Artists/Hits/02 Guest.mp3", Title: "Guest Appearance", Album: "Hits", Artist: "Guest Singer",
			AlbumArtist: "Various Artists", TrackNumber: 2, DiscNumber: 1, Year: 2024, Date: "2024-03-08", Genre: "Jazz",
			Compilation: true, Duration: 190, Bitrate: 320, SampleRate: 44100, Channels: 2, Codec: "MPEG", CreatedAt: daysAgo(90)},
		{ID: l.talk1, Path: "Podcasts/Weather Talk/01 Fog.mp3", Title: "Fog", Album: "Weather Talk", Artist: "Weather Talk",
			TrackNumber: 1, Year: 2026, Date: "2026-05-04", Duration: 1800, Bitrate: 96, SampleRate: 44100, Channels: 1, Codec: "MPEG",
			CreatedAt: daysAgo(42)},
		{ID: "track-talk-2", Path: "Podcasts/Weather Talk/02 Hail.mp3", Title: "Hail", Album: "Weather Talk", Artist: "Weather Talk",
			TrackNumber: 2, Year: 2026, Date: "2026-06-01", Duration: 1750, Bitrate: 96, SampleRate: 44100, Channels: 1, Codec: "MPEG",
			CreatedAt: daysAgo(14)},
	}
	for i := range tracks {
		tr := &tracks[i]
		if tr.AlbumArtist == "" {
			tr.AlbumArtist = tr.Artist
		}
		tr.LibraryID, tr.Size, tr.Mtime = 1, int64(tr.Duration)*int64(tr.Bitrate)*125, tr.CreatedAt
		tr.AlbumID, tr.AlbumArtistID = util.AlbumID(tr.AlbumArtist, tr.Album), util.ArtistID(tr.AlbumArtist)
		tr.ArtistID = util.ArtistID(tr.Artist)
	}
	write := func(path string, content []byte) string {
		abs := filepath.Join(music, filepath.FromSlash(path))
		s.must(os.MkdirAll(filepath.Dir(abs), 0o755))
		s.must(os.WriteFile(abs, content, 0o644))
		return abs
	}
	write("The Rainy Days/Blue Skies/CD1/01 Rain One.flac", nativeRandBytes(1, 4<<10))
	write("The Rainy Days/Blue Skies/CD2/01 Umbrella (Instrumental).mp3", nativeRandBytes(2, 4<<10))
	write("The Rainy Days/Blue Skies/CD1/01 Rain One.lrc", []byte("[ti:Rain One]\n"+
		"[00:00.50]<00:00.50>Rain <00:00.90>on the <00:01.30>window<00:01.80>\n[00:00.50]窗上的雨\n"+
		"[00:02.00]Hold my hand\n[00:02.00]牵着我的手\n[00:04.00]La la la\n"))
	tone := write("Sine Wave/Tones/01 Tone.wav", nativeWAV(3))
	write("Sine Wave/Tones/01 Tone.lrc", []byte(nativeToneLRC))
	cover := write("The Rainy Days/Blue Skies/cover.png", nativePNG)
	evening := write("The Rainy Days/Blue Skies/CD2/cover.png", nativePNG)

	s.must(a.Store.UpsertTracks(ctx, tracks))
	s.must(a.Store.AddProgramFolder(ctx, 1, "Podcasts"))
	s.must(a.Store.SetSegments(ctx, l.tone, "1:1", []model.Segment{
		{StartMs: 0, EndMs: 1500, Title: "Low", Artist: "Sine Wave"},
		{StartMs: 1500, EndMs: 3000, Title: "High (Instrumental)"},
	}))
	s.must(a.Store.RefreshAll(ctx))
	s.must(a.Store.SetAlbumCoverPath(ctx, l.blueSkies, cover))
	s.must(a.Store.SetAlbumDiscArt(ctx, l.blueSkies, map[int]string{2: evening}))
	s.must(a.Store.SetArtistMembers(ctx, l.rainyDays, "The Rainy Days", []string{"Sine Wave", "Someone Else"}))
	s.must(a.Store.SetArtistAliases(ctx, l.northernEcho, "Northern Echo", []string{"N. Echo"}, "Northern Echo"))
	fi, err := os.Stat(tone)
	s.must(err)
	s.must(a.Store.SetTrackLoudness(ctx, l.tone, fi.Size(), fi.ModTime().UnixMilli(),
		model.Loudness{Gain: 3.9, Peak: 0.183, Sound: model.SoundSpan{Start: 0.01, Rise: 0.05, Fall: 2.9, End: 2.99}}))

	// Plays of the last weeks and one long ago, for the report and the picks.
	plays := func(track string, days ...int) {
		for i, d := range days {
			at := daysAgo(d) + int64(i)*int64(time.Minute/time.Millisecond)
			_, err := a.Scrobble.Report(ctx, l.listener.ID, "web", model.PlayReport{ID: fmt.Sprintf("%s-%d", track, d), TrackID: track,
				StartedAt: at, Listened: 2000, End: model.PlayEndFinished, Origin: model.PlayOriginUser})
			s.must(err)
		}
	}
	plays(l.rain, 1, 2, 3, 4, 5, 6, 8, 9, 10, 11)
	plays(l.umbrella, 1, 2, 3, 9, 10)
	plays("track-echo", 150, 151, 152)
	plays("track-snow", 40)
	plays("track-feature", 12, 20, 25)
	plays("track-talk-2", 2)
	s.must(a.Store.SetStarred(ctx, l.listener.ID, "track", []string{l.rain, "track-echo"}, true))
	s.must(a.Store.SetStarred(ctx, l.listener.ID, "album", []string{l.blueSkies}, true))
	s.must(a.Store.SetStarred(ctx, l.listener.ID, "artist", []string{l.rainyDays}, true))
	s.must(a.Store.SetRating(ctx, l.listener.ID, "track", l.rain, 5))
	s.must(a.Store.UpsertBookmark(ctx, l.listener.ID, &model.Bookmark{TrackID: l.talk1, PositionMs: 600_000, Comment: "Fog at sea"}))

	mix := []string{l.rain, "track-echo", l.tone}
	_, err = a.Store.SaveDailyMix(ctx, l.listener.ID, store.DailyMixRow{Day: "2026-06-15", TrackIDs: mix, CreatedAt: sampleNow.UnixMilli()}, 0)
	s.must(err)
	_, err = a.Store.SaveWeeklyMix(ctx, l.listener.ID, store.WeeklyMixRow{Week: "2026-06-15", TrackIDs: mix, CreatedAt: sampleNow.UnixMilli()}, 0)
	s.must(err)

	tok, err := a.Auth.CreateSession(t.Context(), guest.ID, sampleAgent, "192.0.2.1")
	s.must(err)
	s.token = tok
	s.call("meRestricted.json", "GET", "/me", nil, 200)
	s.token = ""
	return l
}

// ------------------------------------------------------------------------------- the requests

func (s *sampler) newServer() {
	a, _ := s.newApp()
	s.secrets = append(s.secrets, a.Auth.SetupCode(), "ABCD-EFGH-JKLM")
	s.call("statusNew.json", "GET", "/auth/status", nil, 200)
	s.call("setup.json", "POST", "/auth/setup",
		map[string]any{"username": "admin", "password": "example-password", "setupCode": a.Auth.SetupCode()}, 201)
}

func (s *sampler) demoServer() {
	cryptotest.SetGlobalRandom(s.t, 2)
	s.h, s.token = newDemoEnv(s.t).h, ""
	s.call("demo.json", "GET", "/demo", nil, 200)
	s.call("errorDemo.json", "PUT", "/me", map[string]any{"displayName": "Visitor"}, 403)
}

func (s *sampler) signIn(l *sampleLibrary) {
	s.call("statusSignedOut.json", "GET", "/auth/status", nil, 200)
	s.call("errorUnauthorized.json", "GET", "/me", nil, 401)

	login := map[string]any{"username": "listener", "password": "example-password"}
	web := nativeRequest(s.t, "POST", v1Prefix+"/auth/login", "", login)
	web.Header.Set("User-Agent", sampleAgent)
	s.keep("signIn.json", web, login, 200)
	rec := s.call("token.json", "POST", "/auth/token",
		map[string]any{"username": "listener", "password": "example-password", "device": "Example phone"}, 201)
	s.token = s.secret(rec, "token", "example-token")

	s.call("status.json", "GET", "/auth/status", nil, 200)
	s.call("me.json", "GET", "/me", nil, 200)
}

func (s *sampler) browse(l *sampleLibrary) {
	s.call("home.json", "GET", "/home?reshuffle=true", nil, 200, "random")
	s.call("albums.json", "GET", "/albums?sort=year&order=desc&programs=include", nil, 200)
	s.call("album.json", "GET", "/albums/"+l.blueSkies, nil, 200)
	s.call("albumProgram.json", "GET", "/albums/"+l.talk, nil, 200)
	s.call("artists.json", "GET", "/artists?all=true&sort=name", nil, 200)
	s.call("artistIndex.json", "GET", "/artists/index?all=true", nil, 200)
	s.call("artist.json", "GET", "/artists/"+l.rainyDays, nil, 200)
	s.call("artistMember.json", "GET", "/artists/"+util.ArtistID("Sine Wave"), nil, 200)
	s.call("artistProgram.json", "GET", "/artists/"+util.ArtistID("Weather Talk"), nil, 200)
	s.call("artistMerged.json", "GET", "/artists/"+l.northernEcho, nil, 200)
	s.call("artistsSimilar.json", "GET", "/artists/"+l.rainyDays+"/similar?limit=5", nil, 200)
	s.call("tracks.json", "GET", "/tracks?sort=title&limit=3", nil, 200)
	s.call("track.json", "GET", "/tracks/"+l.rain, nil, 200)
	s.call("segments.json", "GET", "/tracks/"+l.tone+"/segments", nil, 200)
	s.call("genres.json", "GET", "/genres", nil, 200)
	s.call("years.json", "GET", "/years", nil, 200)
	s.call("search.json", "GET", "/search?q=rain&artists=3&albums=3&tracks=3", nil, 200)
	s.call("starred.json", "GET", "/starred", nil, 200)
	s.call("random.json", "GET", "/random?size=10&genre=Pop", nil, 200, "")
	s.call("recentTracks.json", "GET", "/recent-tracks?limit=2", nil, 200)
	s.call("programs.json", "GET", "/programs", nil, 200)
	s.call("lyrics.json", "GET", "/lyrics/"+l.rain, nil, 200)
	s.call("lyricsSegment.json", "GET", "/lyrics/"+l.tone+"?segment=2", nil, 200)
	s.call("loudness.json", "GET", "/loudness/"+l.tone+"?sound=true", nil, 200)
	s.call("report.json", "GET", "/listening/report?period=7d&tz=Asia/Tokyo&limit=3", nil, 200)
	s.call("history.json", "GET", "/listening/history?period=2026-06&tz=Asia/Tokyo&limit=2", nil, 200)
	s.call("daily.json", "GET", "/recommend/daily?tz=Asia/Tokyo", nil, 200)
	s.call("weekly.json", "GET", "/recommend/weekly?tz=Asia/Tokyo", nil, 200)
	s.call("picks.json", "GET", "/recommend/picks", nil, 200, "quick", "tryNew", "rediscover")
	s.call("errorBadRequest.json", "GET", "/albums?limit=0", nil, 400)
	s.call("errorNotFound.json", "GET", "/tracks/unknown", nil, 404)

	var album albumDetail
	s.must(json.Unmarshal(s.answers["album.json"], &album))
	s.call("", "GET", "/cover/"+album.CoverArt+"?size=300", nil, 200)
	s.call("coverColors.json", "GET", "/cover/"+album.CoverArt+"/colors", nil, 200)
	s.call("", "GET", "/stream/"+l.tone, nil, 200)
	s.call("", "HEAD", "/stream/"+l.tone, nil, 200)
	s.call("", "GET", "/download/"+l.tone, nil, 200)
	s.call("", "HEAD", "/download/"+l.tone, nil, 200)
	s.call("", "GET", "/download/album/"+l.blueSkies, nil, 200)
}

func (s *sampler) play(l *sampleLibrary) {
	time.Sleep(time.Minute)
	now := util.NowMs()
	s.call("", "POST", "/now-playing", map[string]any{"trackId": l.rain, "player": "Example phone"}, 204)
	s.events(l)
	play := func(id, track string, listened float64, end string) map[string]any {
		return map[string]any{"id": id, "trackId": track, "startedAt": now - 300_000, "listened": listened, "end": end, "origin": "user"}
	}
	s.call("plays.json", "POST", "/plays", map[string]any{"player": "Example phone", "plays": []any{
		play("play-1", l.rain, 185.4, "finished"), play("play-2", l.umbrella, 4.5, "next"),
		play("play-3", l.umbrella, 12, "other"), play("play-4", "unknown", 60, "finished"),
	}}, 200)
	s.call("next.json", "POST", "/recommend/next", map[string]any{
		"queue": []any{
			map[string]any{"trackId": l.rain, "origin": "user", "listened": 185.4, "end": "finished"},
			map[string]any{"trackId": l.umbrella, "origin": "auto"},
		},
		"current": 1, "similarTo": l.rain, "limit": 20, "filter": map[string]any{"skipLongTracks": true, "longTrackMinutes": 10, "skipInstrumentals": true},
	}, 200, "tracks")
	s.call("queueSaved.json", "PUT", "/queue", map[string]any{"trackIds": []string{l.rain, l.tone, l.tone}, "segments": []int{0, 1, 2},
		"currentId": l.tone, "currentIndex": 2, "positionMs": 1800, "ageMs": 2000, "player": "Example phone"}, 200)
	s.call("queue.json", "GET", "/queue", nil, 200)

	s.call("bookmarks.json", "GET", "/bookmarks?trackIds="+l.talk1+","+l.rain, nil, 200)
	s.call("bookmark.json", "PUT", "/bookmarks/"+l.talk1, map[string]any{"positionMs": 900_000, "ageMs": 0}, 200)
	s.call("errorOutdated.json", "PUT", "/bookmarks/"+l.talk1, map[string]any{"positionMs": 700_000, "ageMs": 60_000}, 409)
	s.call("", "DELETE", "/bookmarks/"+l.talk1+"?ageMs=0", nil, 204)

	s.call("", "POST", "/star", map[string]any{"type": "album", "ids": []string{l.hits}, "starred": true, "ageMs": 0}, 204)
	s.call("", "POST", "/rating", map[string]any{"type": "album", "id": l.hits, "rating": 4, "ageMs": 0}, 204)
}

func (s *sampler) events(l *sampleLibrary) {
	ctx, cancel := context.WithCancel(s.t.Context())
	r := nativeRequest(s.t, "GET", v1Prefix+"/events", s.token, nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.serve(rec, r)
	}()
	synctest.Wait()
	l.app.Bus.Publish(events.Library("scan"))
	synctest.Wait()
	cancel()
	<-done
	s.add("events.txt", r, nil, rec, 200)
}

func (s *sampler) playlists(l *sampleLibrary) {
	var saved struct{ ID, Version string }
	keep := func(name, method, target string, body any, status int) {
		s.must(json.Unmarshal(s.call(name, method, target, body, status).Body.Bytes(), &saved))
	}
	keep("playlistCreated.json", "POST", "/playlists",
		map[string]any{"name": "Rainy evening", "comment": "For the way home", "public": true, "trackIds": []string{l.rain, l.tone}}, 201)
	at := "/playlists/" + saved.ID
	keep("playlistAppended.json", "POST", at+"/tracks", map[string]any{"trackIds": []string{l.umbrella, l.umbrella}}, 200)
	s.call("playlist.json", "GET", at, nil, 200)
	keep("playlistReordered.json", "PUT", at+"/tracks",
		map[string]any{"trackIds": []string{l.umbrella, l.rain, l.tone, l.umbrella}, "ifVersion": saved.Version}, 200)
	keep("playlistRemoved.json", "DELETE", at+"/tracks", map[string]any{"positions": []int{0, 3}, "ifVersion": saved.Version}, 200)
	keep("playlistUpdated.json", "PUT", at, map[string]any{"name": "Rainy night", "comment": "", "public": false}, 200)
	s.call("playlists.json", "GET", "/playlists", nil, 200)
	s.call("", "GET", at+"/export", nil, 200)
	s.call("playlistImport.json", "POST", "/playlists/import/preview", map[string]any{"libraryId": 1, "baseDir": "The Rainy Days",
		"text": "#EXTM3U\nBlue Skies/CD1/01 Rain One.flac\nBlue Skies/99 Nothing.mp3\nhttps://stream.example.com/live\n"}, 200)
	s.call("", "DELETE", at, nil, 204)
}

func (s *sampler) radios(l *sampleLibrary) {
	mine := s.token
	s.token = l.adminToken
	body := map[string]any{"name": "Example FM", "streamUrl": "https://stream.example.com/live", "homepageUrl": "https://radio.example.com"}
	var station model.RadioStation
	s.must(json.Unmarshal(s.call("radioCreated.json", "POST", "/radios", body, 201).Body.Bytes(), &station))
	body["name"] = "Example FM 2"
	s.call("radio.json", "PUT", "/radios/"+station.ID, body, 200)
	s.token = mine
	s.call("radios.json", "GET", "/radios", nil, 200)
	s.call("errorForbidden.json", "DELETE", "/radios/"+station.ID, nil, 403)
	s.token = l.adminToken
	s.call("", "DELETE", "/radios/"+station.ID, nil, 204)
	s.token = mine
}

func (s *sampler) scrobbling(l *sampleLibrary) {
	key := strings.Repeat("01", 16)
	set := l.app.Settings(s.t.Context())
	set.LastfmEnabled, set.ListenBrainzEnabled = true, true
	s.must(l.app.Store.SaveSettings(s.t.Context(), set))
	s.must(l.app.Scrobble.SetLastfmCredentials(s.t.Context(), &key, new(strings.Repeat("fe", 16))))
	s.secrets = append(s.secrets, key, "example-key")

	rec := s.call("lastfmAuth.json", "POST", "/me/scrobbling/lastfm/auth", map[string]any{"callback": "https://rainy.example.com/linked"}, 200)
	link, err := url.Parse(nativeJSON[map[string]string](s.t, rec, 200)["url"])
	s.must(err)
	back, err := url.Parse(link.Query().Get("cb"))
	s.must(err)
	s.call("scrobblingLinked.json", "POST", "/me/scrobbling/lastfm",
		map[string]any{"token": "example-token", "state": back.Query().Get("state")}, 200)
	s.call("scrobblingLinkedListenBrainz.json", "POST", "/me/scrobbling/listenbrainz", map[string]any{"token": "example-token"}, 200)
	s.call("scrobblingUpdated.json", "PUT", "/me/scrobbling/listenbrainz", map[string]any{"enabled": false}, 200)
	s.call("scrobbling.json", "GET", "/me/scrobbling", nil, 200)
	s.call("", "DELETE", "/me/scrobbling/lastfm", nil, 204)
}

func (s *sampler) account(l *sampleLibrary) {
	var sessions []model.SessionInfo
	s.must(json.Unmarshal(s.call("sessions.json", "GET", "/me/sessions", nil, 200).Body.Bytes(), &sessions))
	for _, other := range sessions {
		if !other.Current {
			s.call("", "DELETE", "/me/sessions/"+other.ID, nil, 204)
		}
	}
	s.call("", "DELETE", "/me/sessions", nil, 204)
	s.call("meUpdated.json", "PUT", "/me", map[string]any{"displayName": "Rainy Listener", "email": ""}, 200)
	s.call("preferences.json", "GET", "/me/preferences", nil, 200)
	s.call("preferencesUpdated.json", "PUT", "/me/preferences", map[string]any{"longTrackMinutes": 15, "skipInstrumentals": false}, 200)
	s.secret(s.call("apiKey.json", "POST", "/me/apikey", nil, 200), "apiKey", "example-api-key")
	s.call("", "DELETE", "/me/apikey", nil, 204)

	s.secret(s.call("totpSetup.json", "POST", "/me/totp/setup", nil, 200), "secret", "example-secret")
	s.call("", "DELETE", "/me/totp/setup", nil, 204)
	setup := nativeJSON[totpSetupResponse](s.t, nativeServe(s.t, s.h, nativeRequest(s.t, "POST", v1Prefix+"/me/totp/setup", s.token, nil)), 200)
	confirm := func() map[string]any {
		time.Sleep(time.Minute) // each code works once
		return map[string]any{"password": "example-password", "code": testTOTP(s.t, setup.Secret, 0)}
	}
	s.secret(s.call("totpEnabled.json", "PUT", "/me/totp", confirm(), 200), "appPassword", "example-app-password")
	s.secret(s.call("appPassword.json", "POST", "/me/app-password", nil, 200), "appPassword", "example-app-password")
	s.call("meTwoFactor.json", "GET", "/me", nil, 200)
	login := map[string]any{"username": "listener", "password": "example-password", "device": "Example tablet"}
	mine := s.token
	s.token = ""
	s.call("errorTotpRequired.json", "POST", "/auth/token", login, 401)
	s.token = mine
	s.call("totpDisabled.json", "DELETE", "/me/totp", confirm(), 200)

	s.call("", "PUT", "/me/password", map[string]any{"currentPassword": "example-password", "newPassword": "example-new-password"}, 204)
	s.call("", "POST", "/auth/logout", nil, 204)
}
