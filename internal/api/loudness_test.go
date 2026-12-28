package api

import (
	"os/exec"
	"path/filepath"
	"testing"

	"rainy/internal/loudness"
	"rainy/internal/model"
	"rainy/internal/transcode"
)

func TestNativeLoudness(t *testing.T) {
	e := newNativeEnv(t)
	nativeErrorCode(t, e.do("GET", "/loudness/"+e.id("tone"), "", nil), 401)
	nativeErrorCode(t, e.do("GET", "/loudness/unknown", e.bobTok, nil), 404)
	nativeErrorCode(t, e.do("GET", "/loudness/"+e.id("gone"), e.bobTok, nil), 404)

	if _, err := exec.LookPath("ffmpeg"); err == nil {
		l := nativeJSON[model.Loudness](t, e.do("GET", "/loudness/"+e.id("tone"), e.bobTok, nil), 200)
		if l.Gain == 0 || l.Peak <= 0 || l.Sound.End <= l.Sound.Start {
			t.Fatalf("tone %+v", l)
		}
		// A loudness stored without the sound span stays the answer until the span is asked for.
		tone := e.tr["tone"]
		if err := e.app.Store.SetTrackLoudness(t.Context(), tone.ID, tone.Size, tone.Mtime, model.Loudness{Gain: -2, Peak: 1}); err != nil {
			t.Fatal(err)
		}
		if l := nativeJSON[model.Loudness](t, e.do("GET", "/loudness/"+tone.ID, e.bobTok, nil), 200); l != (model.Loudness{Gain: -2, Peak: 1}) {
			t.Fatalf("stored %+v", l)
		}
		if again := nativeJSON[model.Loudness](t, e.do("GET", "/loudness/"+tone.ID+"?sound=true", e.bobTok, nil), 200); again != l {
			t.Fatalf("measured again %+v, want %+v", again, l)
		}
		// The fixture mp3 is random bytes.
		nativeErrorCode(t, e.do("GET", "/loudness/"+e.id("one"), e.bobTok, nil), 503)
	}

	e.app.Loudness = loudness.New(loudness.Options{Store: e.app.Store, Transcoder: transcode.New(filepath.Join(t.TempDir(), "no-ffmpeg"))})
	e.h = New(e.app).Routes()
	if code := nativeErrorCode(t, e.do("GET", "/loudness/"+e.id("one"), e.bobTok, nil), 503); code != CodeUnavailable {
		t.Fatal(code)
	}
}
