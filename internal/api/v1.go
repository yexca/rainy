package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"reflect"

	"github.com/go-chi/chi/v5"

	"rainy/internal/auth"
)

// testdata/v1.txt lists what each revision added; TestV1Manifest says how to raise it.
const apiRevision = 1

const v1Prefix = "/v1"

// endpoint is what /api/v1 declares about one of its endpoints: the query parameters and the JSON body it takes.
type endpoint struct {
	method, path string
	query        []param
	body         reflect.Type
}

type input interface{ declare(e *endpoint) }

type inputs []input

func (in inputs) declare(e *endpoint) {
	for _, i := range in {
		i.declare(e)
	}
}

type jsonBody struct{ t reflect.Type }

func takes[T any]() jsonBody { return jsonBody{reflect.TypeFor[T]()} }

func (b jsonBody) declare(e *endpoint) { e.body = b.t }

// routes registers the same handlers under /api/v1 and under the old /api. Only v1 holds them to what they declare:
// it refuses other values and hides parameters that are not declared.
type routes struct {
	r        chi.Router
	declared *[]endpoint // nil on the old /api
}

func (s routes) with(middlewares ...func(http.Handler) http.Handler) routes {
	return routes{r: s.r.With(middlewares...), declared: s.declared}
}

func (s routes) get(path string, h http.HandlerFunc, in ...input) {
	s.handle(http.MethodGet, path, h, in)
}
func (s routes) head(path string, h http.HandlerFunc, in ...input) {
	s.handle(http.MethodHead, path, h, in)
}
func (s routes) post(path string, h http.HandlerFunc, in ...input) {
	s.handle(http.MethodPost, path, h, in)
}
func (s routes) put(path string, h http.HandlerFunc, in ...input) {
	s.handle(http.MethodPut, path, h, in)
}
func (s routes) delete(path string, h http.HandlerFunc, in ...input) {
	s.handle(http.MethodDelete, path, h, in)
}

func (s routes) handle(method, path string, h http.HandlerFunc, in inputs) {
	if s.declared == nil {
		s.r.MethodFunc(method, path, h)
		return
	}
	e := endpoint{method: method, path: path}
	in.declare(&e)
	*s.declared = append(*s.declared, e)
	s.r.MethodFunc(method, path, e.checked(h))
}

func (a *API) routesShared(r routes) {
	a.routesAuth(r)
	user := r.with(auth.RequireUser)
	a.routesLibrary(user)
	a.routesAnnotations(user)
	a.routesPlays(user)
	a.routesPlaylists(user)
	a.routesQueue(user)
	a.routesMedia(user)
	a.routesRadio(user)
	a.routesEvents(user)
	a.routesListening(user)
	a.routesRecommend(user)
	a.routesPrograms(user)
	user.get("/demo", a.demoInfo)
}

// routesV1 returns what v1 declares. An endpoint that the old /api does not get is registered here.
func (a *API) routesV1(r chi.Router) []endpoint {
	var declared []endpoint
	v1 := routes{r: r, declared: &declared}
	a.routesShared(v1)
	a.routesSessions(v1)
	a.routesPreferences(v1)
	return declared
}

// routesOld is the /api of before v1, for pages and apps from then. Drop it with every use of isV1.
func (a *API) routesOld(r chi.Router) {
	old := routes{r: r}
	a.routesShared(old)
	user := old.with(auth.RequireUser)
	user.post("/scrobble", a.annScrobble)
	user.post("/skip", a.annSkip)
	user.post("/recommend/mix", a.recommendMix)
}

type v1Key struct{}

func v1Endpoint(r *http.Request) (endpoint, bool) {
	e, ok := r.Context().Value(v1Key{}).(endpoint)
	return e, ok
}

func isV1(r *http.Request) bool {
	_, ok := v1Endpoint(r)
	return ok
}

func (e endpoint) checked(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		query, err := e.checkQuery(r.URL.RawQuery)
		if err != nil {
			writeErr(w, r, err)
			return
		}
		r = r.WithContext(context.WithValue(r.Context(), v1Key{}, e))
		u := *r.URL
		u.RawQuery = query.Encode()
		r.URL = &u
		next(w, r)
	}
}

// checkQuery returns the declared parameters that have a value.
func (e endpoint) checkQuery(raw string) (url.Values, error) {
	given, err := url.ParseQuery(raw)
	if err != nil {
		return nil, badRequest("the query string is malformed")
	}
	out := url.Values{}
	for _, p := range e.query {
		v, err := p.value(given[p.name])
		if err != nil {
			return nil, err
		}
		if v != "" {
			out.Set(p.name, v)
		} else if p.required {
			return nil, badRequest("%s is required", p.name)
		}
	}
	return out, nil
}

const requiredField = "required"

// checkBody refuses a decoded body without the fields tagged v1:"required".
func (e endpoint) checkBody(dst any) error {
	v := reflect.ValueOf(dst).Elem()
	if v.Type() != e.body {
		return fmt.Errorf("%s %s decodes a %s, which it does not declare", e.method, e.path, v.Type())
	}
	for i := range v.NumField() {
		if v.Type().Field(i).Tag.Get("v1") != requiredField {
			continue
		}
		if v.Field(i).IsNil() {
			return badRequest("%s is required", jsonName(v.Type().Field(i)))
		}
	}
	return nil
}
