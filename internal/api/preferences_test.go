package api

import (
	"testing"

	"rainy/internal/model"
)

func TestPreferences(t *testing.T) {
	e := newNativeEnv(t)
	const path = "/v1/me/preferences"
	nativeErrorCode(t, e.do("GET", path, "", nil), 401)
	nativeErrorCode(t, e.do("PUT", path, "", map[string]any{}), 401)
	get := func(token string) model.Preferences {
		t.Helper()
		return nativeJSON[model.Preferences](t, e.do("GET", path, token, nil), 200)
	}
	if got := get(e.aliceTok); got != model.DefaultPreferences() {
		t.Fatalf("never saved: %+v", got)
	}

	saved := nativeJSON[model.Preferences](t, e.do("PUT", path, e.aliceTok, map[string]any{"skipInstrumentals": false, "longTrackMinutes": 600}), 200)
	if saved.UpdatedAt == 0 || saved.SkipInstrumentals || saved.LongTrackMinutes != 600 || !saved.SkipLongTracks {
		t.Fatalf("saved %+v", saved)
	}
	for _, body := range []map[string]any{{"longTrackMinutes": 0}, {"longTrackMinutes": 601, "skipLongTracks": false}, {"skipLongTracks": "no"}} {
		nativeErrorCode(t, e.do("PUT", path, e.aliceTok, body), 400)
	}
	if got := get(e.aliceTok); got != saved {
		t.Fatalf("a refused change was stored: %+v", got)
	}
	if got := get(e.adminTok); got != model.DefaultPreferences() {
		t.Fatalf("another user's preferences: %+v", got)
	}
}
