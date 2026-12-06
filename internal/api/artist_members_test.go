package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"rainy/internal/metasearch"
	"rainy/internal/model"
)

func memberSummary(ms []model.ArtistMember) []string {
	out := []string{}
	for _, m := range ms {
		s := m.Name
		if m.HasPage {
			s += "*"
		}
		out = append(out, s)
	}
	return out
}

// Managers set a group's members; every user sees them on the group's page and the group on
// each member's page. Listeners cannot change them, and bad lists are refused.
func TestArtistMembersEndpoints(t *testing.T) {
	e := newNativeEnv(t)
	path := "/manage/artists/" + e.rainyDays + "/members"
	body := map[string]any{"members": []string{"Guest Singer", "Synthetic Member"}}

	if rec := e.do(http.MethodPut, path, e.aliceTok, body); rec.Code != http.StatusForbidden {
		t.Fatalf("listener: %d", rec.Code)
	}
	if d := nativeJSON[artistDetail](t, e.do(http.MethodGet, "/artists/"+e.sineWave, e.aliceTok, nil), 200); d.Members == nil || d.MemberOf == nil ||
		len(d.Members)+len(d.MemberOf) != 0 {
		t.Fatalf("no members: %+v %+v", d.Members, d.MemberOf)
	}

	got := nativeJSON[artistMembers](t, e.do(http.MethodPut, path, e.adminTok, body), 200)
	if s := memberSummary(got.Members); len(s) != 2 || s[0] != "Guest Singer*" || s[1] != "Synthetic Member" {
		t.Fatalf("saved members %q", s)
	}
	d := nativeJSON[artistDetail](t, e.do(http.MethodGet, "/artists/"+e.rainyDays, e.aliceTok, nil), 200)
	if s := memberSummary(d.Members); len(s) != 2 || s[0] != "Guest Singer*" || d.Members[0].ID != e.guest || len(d.MemberOf) != 0 {
		t.Fatalf("group page members %q, groups %+v", s, d.MemberOf)
	}
	d = nativeJSON[artistDetail](t, e.do(http.MethodGet, "/artists/"+e.guest, e.aliceTok, nil), 200)
	if s := memberSummary(d.MemberOf); len(s) != 1 || s[0] != "The Rainy Days*" || d.MemberOf[0].CoverArt == "" {
		t.Fatalf("member page groups %q", s)
	}

	if rec := e.do(http.MethodPut, "/manage/artists/unknown/members", e.adminTok, body); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown group: %d", rec.Code)
	}
	if rec := e.do(http.MethodPut, path, e.adminTok, map[string]any{"members": []string{"the rainy days"}}); rec.Code != http.StatusBadRequest {
		t.Fatalf("member of itself: %d", rec.Code)
	}
	if got := nativeJSON[artistMembers](t, e.do(http.MethodPut, path, e.adminTok, map[string]any{"members": []string{}}), 200); got.Members == nil || len(got.Members) != 0 {
		t.Fatalf("cleared %+v", got.Members)
	}
}

// Managers list every group with its members and remove a list; listeners can do neither.
func TestArtistGroupsEndpoints(t *testing.T) {
	e := newNativeEnv(t)
	path := "/manage/artists/" + e.rainyDays + "/members"
	nativeJSON[artistMembers](t, e.do(http.MethodPut, path, e.adminTok, map[string]any{"members": []string{"Guest Singer"}}), 200)

	if rec := e.do(http.MethodGet, "/manage/artist-groups", e.aliceTok, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("listener list: %d", rec.Code)
	}
	if rec := e.do(http.MethodDelete, path, e.aliceTok, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("listener delete: %d", rec.Code)
	}
	groups := nativeJSON[[]model.ArtistGroup](t, e.do(http.MethodGet, "/manage/artist-groups", e.adminTok, nil), 200)
	if len(groups) != 1 || groups[0].ID != e.rainyDays || !groups[0].HasPage || len(memberSummary(groups[0].Members)) != 1 ||
		memberSummary(groups[0].Members)[0] != "Guest Singer*" {
		t.Fatalf("groups %+v", groups)
	}

	nativeExpect(t, e.do(http.MethodDelete, path, e.adminTok, nil), http.StatusNoContent)
	nativeExpect(t, e.do(http.MethodDelete, path, e.adminTok, nil), http.StatusNotFound)
	if groups := nativeJSON[[]model.ArtistGroup](t, e.do(http.MethodGet, "/manage/artist-groups", e.adminTok, nil), 200); groups == nil || len(groups) != 0 {
		t.Fatalf("after delete %+v", groups)
	}
}

// mbWeb answers MusicBrainz requests for "The Rainy Days" without the network.
type mbWeb struct{ calls int }

func (m *mbWeb) RoundTrip(r *http.Request) (*http.Response, error) {
	m.calls++
	rec := httptest.NewRecorder()
	switch {
	case r.URL.Host != "musicbrainz.org":
		rec.WriteHeader(http.StatusNotFound)
	case r.URL.Path == "/ws/2/artist":
		_, _ = io.WriteString(rec, `{"artists":[{"id":"00000000-0000-4000-8000-000000000001","type":"Group","name":"The Rainy Days"}]}`)
	default:
		_, _ = io.WriteString(rec, `{"id":"00000000-0000-4000-8000-000000000001","name":"The Rainy Days","type":"Group","relations":[
			{"type":"member of band","direction":"backward","target-type":"artist","artist":{"id":"00000000-0000-4000-8000-00000000000a","name":"Synthetic Singer"}}]}`)
	}
	resp := rec.Result()
	resp.Request = r
	return resp, nil
}

// The MusicBrainz suggestion is refused while online metadata is off and for listeners;
// once an administrator turns it on, managers get the candidate groups with their members.
func TestArtistMembersMusicBrainz(t *testing.T) {
	e := newNativeEnv(t)
	web := &mbWeb{}
	e.app.Metadata = metasearch.New(&http.Client{Transport: web})
	e.app.Metadata.SetMusicBrainzInterval(0)
	path := "/manage/artists/" + e.rainyDays + "/members/musicbrainz"

	if code := nativeErrorCode(t, e.do(http.MethodGet, path, e.adminTok, nil), http.StatusForbidden); code != CodeForbidden || web.calls != 0 {
		t.Fatalf("disabled: %q, %d requests", code, web.calls)
	}
	if rec := e.do(http.MethodPut, "/admin/settings", e.adminTok, map[string]any{"onlineMetadata": true}); rec.Code != http.StatusOK {
		t.Fatalf("enabling: %d", rec.Code)
	}
	if rec := e.do(http.MethodGet, path, e.aliceTok, nil); rec.Code != http.StatusForbidden || web.calls != 0 {
		t.Fatalf("listener: %d, %d requests", rec.Code, web.calls)
	}
	if rec := e.do(http.MethodGet, "/manage/artists/unknown/members/musicbrainz", e.adminTok, nil); rec.Code != http.StatusNotFound || web.calls != 0 {
		t.Fatalf("unknown artist: %d", rec.Code)
	}
	got := nativeJSON[struct {
		Candidates []metasearch.GroupCandidate `json:"candidates"`
	}](t, e.do(http.MethodGet, path, e.adminTok, nil), http.StatusOK)
	if len(got.Candidates) != 1 || got.Candidates[0].Name != "The Rainy Days" || len(got.Candidates[0].Members) != 1 ||
		got.Candidates[0].Members[0].Name != "Synthetic Singer" || web.calls != 2 {
		t.Fatalf("candidates %+v, %d requests", got.Candidates, web.calls)
	}
}
