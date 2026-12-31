// Package outbound builds every outbound HTTP client: docs/architecture/contract.md §5.20.
package outbound

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	DefaultDialTimeout           = 10 * time.Second
	DefaultResponseHeaderTimeout = 30 * time.Second
	DefaultMaxResponseHeader     = 1 << 20
)

var (
	ErrRedirect = errors.New("redirect refused")
	ErrTooLarge = errors.New("response too large")
)

type Redirects struct {
	Max         int
	HTTPSOnly   bool
	NoDowngrade bool
	Allow       func(target, first *url.URL) bool
}

func (r Redirects) Check(req *http.Request, via []*http.Request) error {
	if r.Max <= 0 {
		return http.ErrUseLastResponse
	}
	host := req.URL.Hostname()
	if len(via) > r.Max {
		return fmt.Errorf("%w: more than %d redirects (last to %s)", ErrRedirect, r.Max, host)
	}
	scheme := req.URL.Scheme
	switch {
	case scheme != "https" && scheme != "http",
		scheme == "http" && (r.HTTPSOnly || r.NoDowngrade && reachedHTTPS(via)),
		req.URL.User != nil,
		host == "",
		r.Allow != nil && !r.Allow(req.URL, via[0].URL):
		return fmt.Errorf("%w: to %s", ErrRedirect, host)
	}
	return nil
}

func reachedHTTPS(via []*http.Request) bool {
	for _, r := range via {
		if r.URL.Scheme == "https" {
			return true
		}
	}
	return false
}

func SameHost(target, first *url.URL) bool {
	return strings.EqualFold(target.Hostname(), first.Hostname())
}

type TransportOptions struct {
	DialTimeout           time.Duration
	ResponseHeaderTimeout time.Duration
	DialContext           func(ctx context.Context, network, addr string) (net.Conn, error)
	Proxy                 func(*http.Request) (*url.URL, error)
}

func NewTransport(o TransportOptions) *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = o.Proxy
	if t.Proxy == nil {
		t.Proxy = http.ProxyFromEnvironment
	}
	t.DialContext = o.DialContext
	if t.DialContext == nil {
		d := o.DialTimeout
		if d <= 0 {
			d = DefaultDialTimeout
		}
		t.DialContext = (&net.Dialer{Timeout: d, KeepAlive: 30 * time.Second}).DialContext
	}
	t.ResponseHeaderTimeout = o.ResponseHeaderTimeout
	if t.ResponseHeaderTimeout <= 0 {
		t.ResponseHeaderTimeout = DefaultResponseHeaderTimeout
	}
	t.MaxResponseHeaderBytes = DefaultMaxResponseHeader
	return t
}

type Options struct {
	Timeout   time.Duration
	Transport http.RoundTripper
	Redirects Redirects
}

func NewClient(o Options) *http.Client {
	t := o.Transport
	if t == nil {
		t = NewTransport(TransportOptions{})
	}
	return &http.Client{Timeout: o.Timeout, Transport: t, CheckRedirect: o.Redirects.Check}
}

func ReadAll(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, ErrTooLarge
	}
	return data, nil
}
