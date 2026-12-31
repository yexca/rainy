package api

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"net/http"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

const manifestFile = "testdata/v1.txt"

// facts are the lines of the manifest for an endpoint.
func (e endpoint) facts() []string {
	name := e.method + " " + e.path
	out := []string{name}
	for _, p := range e.query {
		fact := name + " ?" + p.name
		if p.kind == kindEnum {
			for _, v := range p.values {
				out = append(out, fact+"="+v)
			}
			continue
		}
		fact += " " + string(p.kind)
		switch {
		case p.kind == kindList:
			fact += fmt.Sprintf(" of at most %d", p.hi)
		case p.hi == math.MaxInt64:
			fact += fmt.Sprintf(" %d..", p.lo)
		case p.kind == kindInteger || p.kind == kindNumber:
			fact += fmt.Sprintf(" %d..%d", p.lo, p.hi)
		}
		if p.required {
			fact += " " + requiredField
		}
		out = append(out, fact)
	}
	if e.body != nil {
		out = append(out, fieldFacts(name+" ", e.body)...)
	}
	return out
}

func fieldFacts(prefix string, t reflect.Type) []string {
	var out []string
	for i := range t.NumField() {
		f := t.Field(i)
		if f.Anonymous {
			out = append(out, fieldFacts(prefix, f.Type)...)
			continue
		}
		name, ft := prefix+"."+jsonName(f), f.Type
		if ft.Kind() == reflect.Pointer {
			ft = ft.Elem()
		}
		if ft.Kind() == reflect.Slice {
			name, ft = name+"[]", ft.Elem()
		}
		if ft.Kind() == reflect.Struct {
			out = append(out, name)
			out = append(out, fieldFacts(name, ft)...)
			continue
		}
		kinds := map[reflect.Kind]string{reflect.String: "string", reflect.Bool: "boolean", reflect.Int: "integer",
			reflect.Int64: "integer", reflect.Float64: "number"}
		fact := name + " " + kinds[ft.Kind()]
		if kinds[ft.Kind()] == "" {
			panic("the manifest has no name for the type of " + name)
		}
		if f.Tag.Get("v1") == requiredField {
			fact += " " + requiredField
		}
		out = append(out, fact)
	}
	return out
}

type revision struct {
	number int
	sum    string
	lines  []string
}

func (r revision) checksum() string {
	h := sha256.Sum256([]byte(strings.Join(r.lines, "\n")))
	return hex.EncodeToString(h[:6])
}

var revisionHeader = regexp.MustCompile(`^revision (\d+) (\S+)$`)

func parseManifest(text string) ([]revision, error) {
	var revs []revision
	for line := range strings.SplitSeq(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		if m := revisionHeader.FindStringSubmatch(line); m != nil {
			n, err := strconv.Atoi(m[1])
			if err != nil || n != len(revs)+1 {
				return nil, fmt.Errorf("revisions must count up from 1, found %q after %d", line, len(revs))
			}
			revs = append(revs, revision{number: n, sum: m[2]})
			continue
		}
		if len(revs) == 0 {
			if strings.HasPrefix(line, "#") {
				continue
			}
			return nil, fmt.Errorf("%q comes before the first revision", line)
		}
		last := &revs[len(revs)-1]
		last.lines = append(last.lines, line)
	}
	return revs, nil
}

// checkManifest compares what v1 declares with the manifest and says what to do about each difference.
func checkManifest(text string, declared []endpoint, current int) []string {
	revs, err := parseManifest(text)
	if err != nil {
		return []string{err.Error()}
	}
	var problems []string
	complain := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }

	var facts []string
	for _, e := range declared {
		facts = append(facts, e.facts()...)
	}
	byInput := map[string]string{}
	for _, f := range facts {
		byInput[firstWords(f, 3)] = f
	}
	changed := map[string]bool{}
	listed := map[string]int{}
	for _, rev := range revs {
		if got := rev.checksum(); got != rev.sum {
			complain("The lines of revision %d changed. Leave the revisions of a release as they are and put additions in a "+
				"new one. Only if no release has revision %d yet, set its checksum to %s.", rev.number, rev.number, got)
		}
		for _, line := range rev.lines {
			if strings.HasPrefix(line, "#") {
				continue
			}
			if before, ok := listed[line]; ok {
				complain("%q is in revisions %d and %d.", line, before, rev.number)
				continue
			}
			listed[line] = rev.number
			if !slices.Contains(facts, line) {
				now := "gone"
				if f := byInput[firstWords(line, 3)]; f != "" {
					now, changed[f] = fmt.Sprintf("now %q", f), true
				}
				complain("%q of revision %d is %s. v1 only grows: bring it back. A change that breaks an app has to wait for "+
					"/api/v2.", line, rev.number, now)
			}
			if at, ok := listed[firstWords(line, 2)]; ok && at < rev.number && strings.HasSuffix(line, " "+requiredField) {
				complain("%q is required, but apps call this endpoint without it since revision %d. Make it optional.", line, at)
			}
		}
	}
	for _, f := range facts {
		if _, ok := listed[f]; !ok && !changed[f] {
			complain("%q is new. Add the line to %s under \"revision %d\" and set apiRevision to %d, or use the last revision if no "+
				"release has it yet.", f, manifestFile, len(revs)+1, len(revs)+1)
		}
	}
	if current != len(revs) {
		complain("apiRevision is %d, but the last revision in %s is %d.", current, manifestFile, len(revs))
	}
	return problems
}

// firstWords(fact, 2) is the endpoint, firstWords(fact, 3) its parameter or field.
func firstWords(fact string, n int) string {
	words := strings.Fields(fact)
	return strings.Join(words[:min(n, len(words))], " ")
}

func v1Declared(t *testing.T) []endpoint {
	t.Helper()
	return New(nil).routesV1(chi.NewRouter())
}

// Apps in the stores rely on every line of the manifest for as long as v1 exists.
func TestV1Manifest(t *testing.T) {
	text, err := os.ReadFile(manifestFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range checkManifest(string(text), v1Declared(t), apiRevision) {
		t.Error(p)
	}
}

func TestV1ManifestCatchesChanges(t *testing.T) {
	type before struct {
		Name string `json:"name"`
	}
	type after struct {
		Name string `json:"name"`
		Note string `json:"note"`
	}
	base := func() []endpoint {
		return []endpoint{
			{method: "GET", path: "/songs", query: []param{oneOf("sort", "name", "year"), integer("limit", 1, 10)}},
			{method: "PUT", path: "/songs/{id}", body: reflect.TypeFor[before]()},
		}
	}
	manifest := func(revs ...[]string) string {
		var b strings.Builder
		b.WriteString("# a comment\n")
		for i, lines := range revs {
			fmt.Fprintf(&b, "\nrevision %d %s\n%s\n", i+1, revision{lines: lines}.checksum(), strings.Join(lines, "\n"))
		}
		return b.String()
	}
	first := []string{"GET /songs", "GET /songs ?sort=name", "GET /songs ?sort=year", "GET /songs ?limit integer 1..10",
		"PUT /songs/{id}", "PUT /songs/{id} .name string"}
	limit := `"GET /songs ?limit integer 1..10" of revision 1 is `

	for _, c := range []struct {
		name     string
		text     string
		change   func(es []endpoint) []endpoint
		revision int
		want     []string // each is part of a problem; none means no problem at all
	}{
		{name: "unchanged", text: manifest(first), revision: 1},
		{name: "CRLF checkout", text: strings.ReplaceAll(manifest(first), "\n", "\r\n"), revision: 1},
		{name: "endpoint removed", text: manifest(first), revision: 1,
			change: func(es []endpoint) []endpoint { return es[:1] },
			want:   []string{`"PUT /songs/{id}" of revision 1 is gone`, `"PUT /songs/{id} .name string" of revision 1 is gone`}},
		{name: "parameter removed", text: manifest(first), revision: 1,
			change: func(es []endpoint) []endpoint { es[0].query = es[0].query[:1]; return es }, want: []string{limit + "gone"}},
		{name: "range changed", text: manifest(first), revision: 1,
			change: func(es []endpoint) []endpoint { es[0].query[1] = integer("limit", 1, 5); return es },
			want:   []string{limit + `now "GET /songs ?limit integer 1..5"`}},
		{name: "now required", text: manifest(first), revision: 1,
			change: func(es []endpoint) []endpoint { es[0].query[1] = es[0].query[1].need(); return es },
			want:   []string{limit + `now "GET /songs ?limit integer 1..10 required"`}},
		{name: "enum value removed", text: manifest(first), revision: 1,
			change: func(es []endpoint) []endpoint { es[0].query[0] = oneOf("sort", "name"); return es },
			want:   []string{`"GET /songs ?sort=year" of revision 1 is gone`}},
		{name: "addition not listed", text: manifest(first), revision: 1,
			change: func(es []endpoint) []endpoint { es[1].body = reflect.TypeFor[after](); return es },
			want:   []string{`"PUT /songs/{id} .note string" is new. Add the line to testdata/v1.txt under "revision 2" and set apiRevision to 2`}},
		{name: "addition slipped into revision 1", revision: 1,
			text:   strings.Replace(manifest(first), ".name string", ".name string\nPUT /songs/{id} .note string", 1),
			change: func(es []endpoint) []endpoint { es[1].body = reflect.TypeFor[after](); return es },
			want:   []string{"The lines of revision 1 changed"}},
		{name: "addition without a higher apiRevision", text: manifest(first, []string{"PUT /songs/{id} .note string"}), revision: 1,
			change: func(es []endpoint) []endpoint { es[1].body = reflect.TypeFor[after](); return es },
			want:   []string{"apiRevision is 1, but the last revision in testdata/v1.txt is 2"}},
		{name: "addition done right", text: manifest(first, []string{"# PUT /songs/{id} answers with the song", "PUT /songs/{id} .note string"}), revision: 2,
			change: func(es []endpoint) []endpoint { es[1].body = reflect.TypeFor[after](); return es }},
		{name: "required addition", text: manifest(first, []string{"GET /songs ?q string required"}), revision: 2,
			change: func(es []endpoint) []endpoint { es[0].query = append(es[0].query, text("q").need()); return es },
			want:   []string{`"GET /songs ?q string required" is required, but apps call this endpoint without it since revision 1`}},
	} {
		es := base()
		if c.change != nil {
			es = c.change(es)
		}
		got := checkManifest(c.text, es, c.revision)
		if len(got) != len(c.want) {
			t.Errorf("%s: %d problems, want %d:\n%s", c.name, len(got), len(c.want), strings.Join(got, "\n"))
			continue
		}
		for i, want := range c.want {
			if !strings.Contains(got[i], want) {
				t.Errorf("%s: %q, want %q", c.name, got[i], want)
			}
		}
	}
}

// Every endpoint goes through the declarations, and the body it decodes is the one it declares.
func TestV1DeclaresEveryRoute(t *testing.T) {
	e := newNativeEnv(t)
	declared := map[string]bool{}
	for _, d := range v1Declared(t) {
		declared[d.method+" "+v1Prefix+d.path] = true
	}
	routes, ok := e.h.(chi.Routes)
	if !ok {
		t.Fatalf("Routes returned %T", e.h)
	}
	err := chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if !strings.HasPrefix(route, v1Prefix+"/") {
			return nil
		}
		if !declared[method+" "+route] {
			t.Errorf("%s %s takes parameters that v1 does not check: register it with routes", method, route)
		}
		delete(declared, method+" "+route)
		if method == http.MethodGet || method == http.MethodHead {
			return nil
		}
		tok, err := e.app.Auth.CreateSession(t.Context(), e.admin.ID, "test", "127.0.0.1")
		if err != nil {
			return err
		}
		if w := e.do(method, routeParam.ReplaceAllString(route, "x"), tok, "{}"); w.Code >= http.StatusInternalServerError {
			t.Errorf("%s %s: %d %s", method, route, w.Code, w.Body)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for route := range declared {
		t.Errorf("%s is declared but not served", route)
	}
}
