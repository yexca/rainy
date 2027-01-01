package api

import (
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"rainy/internal/util"
)

func TestNativeQueue(t *testing.T) {
	e := newNativeEnv(t)
	nativeErrorCode(t, e.do("GET", "/queue", "", nil), 401)

	q := nativeJSON[queueResponse](t, e.do("GET", "/queue", e.aliceTok, nil), 200)
	if q.TrackIDs == nil || q.Tracks == nil || len(q.TrackIDs) != 0 || q.CurrentID != "" {
		t.Fatalf("empty queue %+v", q)
	}
	body := e.do("GET", "/queue", e.aliceTok, nil).Body.String()
	for _, k := range []string{`"trackIds":[]`, `"currentId":""`, `"currentIndex":-1`, `"positionMs":0`, `"updatedAt":0`, `"tracks":[]`} {
		if !strings.Contains(body, k) {
			t.Errorf("empty queue JSON %s lacks %s", body, k)
		}
	}

	ids := []string{e.id("tone"), e.id("gone"), "deleted", e.id("one"), ""}
	nativeExpect(t, e.do("PUT", "/queue", e.aliceTok, map[string]any{"trackIds": ids, "currentId": e.id("one"), "positionMs": 12345}), 204)
	q = nativeJSON[queueResponse](t, e.do("GET", "/queue", e.aliceTok, nil), 200)
	if !slices.Equal(q.TrackIDs, ids[:4]) || q.CurrentID != e.id("one") || q.PositionMs != 12345 || q.UpdatedAt == 0 || q.ChangedBy != "web" {
		t.Fatalf("queue %+v", q.PlayQueue)
	}
	// Missing and unknown tracks are not returned as playable tracks.
	if got := nativeTrackIDs(q.Tracks); !slices.Equal(got, []string{e.id("tone"), e.id("one")}) {
		t.Fatalf("queue tracks %v", got)
	}
	// Queues are per user.
	if q = nativeJSON[queueResponse](t, e.do("GET", "/queue", e.bobTok, nil), 200); len(q.TrackIDs) != 0 {
		t.Fatal("queue leaked")
	}
	nativeExpect(t, e.do("PUT", "/queue", e.aliceTok, map[string]any{"trackIds": []string{}, "positionMs": -5}), 204)
	if q = nativeJSON[queueResponse](t, e.do("GET", "/queue", e.aliceTok, nil), 200); len(q.TrackIDs) != 0 || q.PositionMs != 0 {
		t.Fatalf("cleared %+v", q)
	}
	nativeErrorCode(t, e.do("PUT", "/queue", e.aliceTok, `{"trackIds": "nope"}`), 400)
	big := make([]string, maxQueueTracks+1)
	nativeErrorCode(t, e.do("PUT", "/queue", e.aliceTok, map[string]any{"trackIds": big}), 400)
}

// Segment positions are kept parallel to the track ids (the empty id and its position are
// dropped); a queue saved without them, as by Subsonic clients, plays whole tracks.
func TestNativeQueueSegments(t *testing.T) {
	e := newNativeEnv(t)
	one, tone := e.id("one"), e.id("tone")
	nativeExpect(t, e.do("PUT", "/queue", e.aliceTok, map[string]any{
		"trackIds": []string{one, "", tone, one}, "segments": []int{2, 7, 0, -3}, "currentId": one}), 204)
	q := nativeJSON[queueResponse](t, e.do("GET", "/queue", e.aliceTok, nil), 200)
	if !slices.Equal(q.Segments, []int{2, 0, 0}) {
		t.Fatalf("segments %v", q.Segments)
	}
	nativeErrorCode(t, e.do("PUT", "/queue", e.aliceTok, map[string]any{"trackIds": []string{one}, "segments": []int{1, 2}}), 400)
	nativeExpect(t, e.do("PUT", "/queue", e.aliceTok, map[string]any{"trackIds": []string{one, tone}}), 204)
	if q = nativeJSON[queueResponse](t, e.do("GET", "/queue", e.aliceTok, nil), 200); !slices.Equal(q.Segments, []int{0, 0}) {
		t.Fatalf("segments without positions %v", q.Segments)
	}
}

// currentIndex (optional) picks which copy of a song queued twice is current; it is kept
// for native and Subsonic clients. An index that does not point at currentId is ignored.
func TestNativeQueueCurrentIndex(t *testing.T) {
	e := newNativeEnv(t)
	one, tone := e.id("one"), e.id("tone")
	put := func(idx any) int {
		t.Helper()
		nativeExpect(t, e.do("PUT", "/queue", e.aliceTok, map[string]any{
			"trackIds": []string{one, "", tone, one}, "currentId": one, "positionMs": 1, "currentIndex": idx}), 204)
		q := nativeJSON[queueResponse](t, e.do("GET", "/queue", e.aliceTok, nil), 200)
		return q.CurrentIndex
	}
	if got := put(3); got != 2 { // the empty id is dropped: index 3 → 2
		t.Fatalf("currentIndex 3 stored as %d, want 2", got)
	}
	if got := put(2); got != 0 { // points at tone: first occurrence of currentId
		t.Fatalf("mismatched index stored as %d, want 0", got)
	}
	if got := put(nil); got != 0 {
		t.Fatalf("no index stored as %d, want 0", got)
	}
}

// A queue saved late does not replace a newer one, and the client says who it is.
func TestNativeQueueAge(t *testing.T) {
	e := newNativeEnv(t)
	one, tone := e.id("one"), e.id("tone")
	put := func(id string, extra string) *httptest.ResponseRecorder {
		return e.do("PUT", "/queue", e.aliceTok, `{"trackIds": ["`+id+`"], "currentId": "`+id+`"`+extra+`}`)
	}
	stored := func() queueResponse {
		t.Helper()
		return nativeJSON[queueResponse](t, e.do("GET", "/queue", e.aliceTok, nil), 200)
	}
	nativeExpect(t, put(one, `, "ageMs": 60000, "player": " Example Phone "`), 204)
	q := stored()
	if q.ChangedBy != "Example Phone" || q.UpdatedAt > util.NowMs()-60_000 {
		t.Fatalf("saved %+v", q.PlayQueue)
	}
	if code := nativeErrorCode(t, put(tone, `, "ageMs": 120000`), 409); code != CodeOutdated {
		t.Fatalf("code %s", code)
	}
	if got := stored(); got.CurrentID != one || got.UpdatedAt != q.UpdatedAt || got.ChangedBy != q.ChangedBy {
		t.Fatalf("the late queue changed %+v", got.PlayQueue)
	}
	for _, extra := range []string{`, "ageMs": 1000`, `, "ageMs": 0, "player": ""`, ``, `, "ageMs": null`} {
		nativeExpect(t, put(tone, extra), 204)
	}
	if got := stored(); got.CurrentID != tone || got.ChangedBy != "web" {
		t.Fatalf("saved without the new fields %+v", got.PlayQueue)
	}

	for _, extra := range []string{`, "ageMs": -1`, `, "ageMs": 1.5`, `, "ageMs": "5"`, `, "player": "` + strings.Repeat("x", maxPlayer+1) + `"`} {
		if code := nativeErrorCode(t, put(one, extra), 400); code != CodeBadRequest {
			t.Errorf("%s: %s", extra, code)
		}
	}
	nativeExpect(t, put(one, `, "player": "`+strings.Repeat("x", maxPlayer)+`"`), 204)
}

// A device recognizes its own queue by the time that v1 answers a save with.
func TestV1QueueSaveAnswersTheStoredTime(t *testing.T) {
	e := newNativeEnv(t)
	one := e.id("one")
	body := map[string]any{"trackIds": []string{one}, "currentId": one, "positionMs": 1000, "ageMs": 60_000}
	stored := func() int64 {
		t.Helper()
		return nativeJSON[queueResponse](t, e.do("GET", onV1+"/queue", e.aliceTok, nil), 200).UpdatedAt
	}
	saved := nativeJSON[queueSaved](t, e.do("PUT", onV1+"/queue", e.aliceTok, body), 200).UpdatedAt
	if saved == 0 || saved > util.NowMs()-60_000 || stored() != saved {
		t.Fatalf("saved at %d, stored %d", saved, stored())
	}
	body["ageMs"] = 120_000
	nativeErrorCode(t, e.do("PUT", onV1+"/queue", e.aliceTok, body), 409)
	if stored() != saved {
		t.Fatal("a refused queue changed the time")
	}
	body["ageMs"] = 0
	if rec := e.do("PUT", onOld+"/queue", e.aliceTok, body); rec.Code != 204 || rec.Body.Len() != 0 || stored() == saved {
		t.Fatalf("the old path: %d %q", rec.Code, rec.Body)
	}
}
