package ytdlp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseURL(t *testing.T) {
	ok := []struct{ in, site, url string }{
		{"https://www.youtube.com/watch?v=synthetic01", SiteYouTube, "https://www.youtube.com/watch?v=synthetic01"},
		{"  https://music.youtube.com/watch?v=synthetic01&list=PLsynthetic" + "#t=3  ", SiteYouTube, "https://music.youtube.com/watch?v=synthetic01&list=PLsynthetic"},
		{"https://m.youtube.com/watch?v=synthetic01", SiteYouTube, "https://www.youtube.com/watch?v=synthetic01"},
		{"http://youtu.be/synthetic01", SiteYouTube, "https://youtu.be/synthetic01"},
		{"youtu.be/synthetic01", SiteYouTube, "https://youtu.be/synthetic01"},
		{"HTTPS://WWW.YOUTUBE.COM/watch?v=synthetic01", SiteYouTube, "https://www.youtube.com/watch?v=synthetic01"},
		{"https://www.bilibili.com/video/BV1Synthetic?p=2", SiteBilibili, "https://www.bilibili.com/video/BV1Synthetic?p=2"},
		{"https://m.bilibili.com/video/BV1Synthetic", SiteBilibili, "https://www.bilibili.com/video/BV1Synthetic"},
		// bilibili's share text: the link is picked out of it.
		{"【Synthetic title-哔哩哔哩】 https://b23.tv/Synth01", SiteBilibili, "https://b23.tv/Synth01"},
		{"https://soundcloud.com/synthetic-artist/synthetic-track", SiteSoundCloud, "https://soundcloud.com/synthetic-artist/synthetic-track"},
		{"soundcloud.com/synthetic-artist/sets/synthetic-set", SiteSoundCloud, "https://soundcloud.com/synthetic-artist/sets/synthetic-set"},
		{"https://m.soundcloud.com/synthetic-artist/synthetic-track", SiteSoundCloud, "https://soundcloud.com/synthetic-artist/synthetic-track"},
		{"https://www.soundcloud.com/synthetic-artist/synthetic-track", SiteSoundCloud, "https://soundcloud.com/synthetic-artist/synthetic-track"},
		// SoundCloud's share tracking parameters are dropped; other parameters stay as written.
		{"https://soundcloud.com/synthetic-artist/synthetic-track?si=0123abcd&utm_source=clipboard&utm_medium=text", SiteSoundCloud, "https://soundcloud.com/synthetic-artist/synthetic-track"},
		{"https://soundcloud.com/synthetic-artist/synthetic-track?in=synthetic-artist/sets/synthetic-set&si=0123abcd", SiteSoundCloud, "https://soundcloud.com/synthetic-artist/synthetic-track?in=synthetic-artist/sets/synthetic-set"},
		// SoundCloud's share text.
		{"Listen to Synthetic Track by Synthetic Artist on #SoundCloud\nhttps://on.soundcloud.com/Synth01", SiteSoundCloud, "https://on.soundcloud.com/Synth01"},
	}
	for _, c := range ok {
		got, err := ParseURL(c.in)
		if err != nil {
			t.Errorf("ParseURL(%q): %v", c.in, err)
			continue
		}
		if got.Site != c.site || got.URL != c.url {
			t.Errorf("ParseURL(%q) = %+v, want %s %s", c.in, got, c.site, c.url)
		}
	}
	for _, short := range []string{"https://b23.tv/Synth01", "https://on.soundcloud.com/Synth01"} {
		if got, _ := ParseURL(short); !got.Short() {
			t.Errorf("%s not marked short", short)
		}
	}
	for _, full := range []string{"https://www.bilibili.com/video/BV1Synthetic", "https://soundcloud.com/synthetic-artist/synthetic-track"} {
		if got, _ := ParseURL(full); got.Short() {
			t.Errorf("%s marked short", full)
		}
	}

	bad := []string{
		"",
		"not a link",
		"https://evil.example.com/watch?v=synthetic01",
		"https://www.youtube.com.example.com/watch?v=synthetic01",
		"https://soundcloud.com.example.com/synthetic-artist/synthetic-track",
		"https://live.bilibili.com/1", // live streams never end
		// SoundCloud's API and embedded player: the player's url parameter could name any page.
		"https://api.soundcloud.com/tracks/1",
		"https://w.soundcloud.com/player/?url=https%3A//api.soundcloud.com/tracks/1",
		// Built from parts so no URL with credentials or a port is spelled out in the source.
		(&url.URL{Scheme: "https", User: url.UserPassword("user", "pw"), Host: "www.youtube.com", Path: "/watch"}).String(),
		(&url.URL{Scheme: "https", Host: "www.youtube.com:8443", Path: "/watch"}).String(),
		"ftp://www.youtube.com/watch?v=synthetic01",
		"file:///etc/passwd",
		"http://192.0.2.1/",
		"https://www.youtube.com/watch?v=" + strings.Repeat("a", maxURLLength),
	}
	for _, in := range bad {
		if got, err := ParseURL(in); !errors.Is(err, ErrInvalid) {
			t.Errorf("ParseURL(%q) = %+v, %v; want ErrInvalid", in, got, err)
		}
	}
}

// shortLinkServer answers every request with one canned response; nothing leaves the test.
type shortLinkServer struct {
	status   int
	location string
	calls    []string
}

func (f *shortLinkServer) RoundTrip(r *http.Request) (*http.Response, error) {
	f.calls = append(f.calls, r.URL.String())
	rec := httptest.NewRecorder()
	if f.location != "" {
		rec.Header().Set("Location", f.location)
	}
	rec.WriteHeader(f.status)
	resp := rec.Result()
	resp.Request = r
	return resp, nil
}

func newShortLinkService(t *testing.T, rt http.RoundTripper) *Service {
	t.Helper()
	dir := t.TempDir()
	s := New(Options{Dir: filepath.Join(dir, "ytdlp"), TmpDir: filepath.Join(dir, "tmp"), Client: &http.Client{Transport: rt}})
	t.Cleanup(s.Close)
	return s
}

func TestResolveShort(t *testing.T) {
	ok := []struct{ link, location, site, url string }{
		{"https://b23.tv/Synth01", "https://www.bilibili.com/video/BV1Synthetic?share_source=copy", SiteBilibili, "https://www.bilibili.com/video/BV1Synthetic?share_source=copy"},
		{"https://on.soundcloud.com/Synth01", "https://soundcloud.com/synthetic-artist/synthetic-track?si=0123abcd&utm_source=clipboard", SiteSoundCloud, "https://soundcloud.com/synthetic-artist/synthetic-track"},
		{"https://on.soundcloud.com/Synth02", "https://m.soundcloud.com/synthetic-artist/sets/synthetic-set", SiteSoundCloud, "https://soundcloud.com/synthetic-artist/sets/synthetic-set"},
	}
	for _, c := range ok {
		srv := &shortLinkServer{status: http.StatusFound, location: c.location}
		target, err := ParseURL(c.link)
		if err != nil {
			t.Fatal(err)
		}
		got, err := newShortLinkService(t, srv).resolveShort(context.Background(), target)
		if err != nil || got.Site != c.site || got.URL != c.url {
			t.Errorf("resolveShort(%s) = %+v, %v; want %s %s", c.link, got, err, c.site, c.url)
		}
		// The redirect itself is never followed: its target is only validated.
		if len(srv.calls) != 1 || srv.calls[0] != c.link {
			t.Errorf("resolveShort(%s) requested %v", c.link, srv.calls)
		}
	}

	bad := []struct {
		link     string
		status   int
		location string
	}{
		{"https://on.soundcloud.com/Synth01", http.StatusFound, "https://www.youtube.com/watch?v=synthetic01"},  // another site
		{"https://b23.tv/Synth01", http.StatusFound, "https://soundcloud.com/synthetic-artist/synthetic-track"}, // another site
		{"https://on.soundcloud.com/Synth01", http.StatusFound, "https://on.soundcloud.com/Synth02"},            // another share link
		{"https://on.soundcloud.com/Synth01", http.StatusFound, "http://192.0.2.1/synthetic-track"},             // not SoundCloud
		{"https://on.soundcloud.com/Synth01", http.StatusFound, "https://soundcloud.com.example.com/x"},         // not SoundCloud
		{"https://on.soundcloud.com/Synth01", http.StatusOK, ""},                                                // no redirect
		{"https://on.soundcloud.com/Synth01", http.StatusNotFound, ""},                                          // unknown link
	}
	for _, c := range bad {
		srv := &shortLinkServer{status: c.status, location: c.location}
		target, _ := ParseURL(c.link)
		got, err := newShortLinkService(t, srv).resolveShort(context.Background(), target)
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("resolveShort(%s → %d %s) = %+v, %v; want ErrInvalid", c.link, c.status, c.location, got, err)
		}
		if len(srv.calls) != 1 {
			t.Errorf("resolveShort(%s → %s) made %d requests", c.link, c.location, len(srv.calls))
		}
	}
}

// blockingTransport waits until the request is canceled.
type blockingTransport struct{}

func (blockingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	<-r.Context().Done()
	return nil, r.Context().Err()
}

func TestResolveShortCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	target, _ := ParseURL("https://on.soundcloud.com/Synth01")
	if _, err := newShortLinkService(t, blockingTransport{}).resolveShort(ctx, target); !errors.Is(err, context.Canceled) {
		t.Errorf("resolveShort with a canceled context: %v", err)
	}
}
