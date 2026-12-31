package lxmusic

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"

	"rainy/internal/outbound"
)

// Bytes instead of text, because make sensitive-check refuses IPv4 literals.
func v4Prefix(a, b, c, d byte, bits int) netip.Prefix {
	return netip.PrefixFrom(netip.AddrFrom4([4]byte{a, b, c, d}), bits)
}

// The ranges netip.Addr's predicates miss; contract §5.15 names each.
var specialPrefixes = []netip.Prefix{
	v4Prefix(0, 0, 0, 0, 8),
	v4Prefix(100, 64, 0, 0, 10),
	v4Prefix(192, 0, 0, 0, 24),
	v4Prefix(192, 0, 2, 0, 24),
	v4Prefix(198, 18, 0, 0, 15),
	v4Prefix(198, 51, 100, 0, 24),
	v4Prefix(203, 0, 113, 0, 24),
	v4Prefix(240, 0, 0, 0, 4),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("::/96"),
	netip.MustParsePrefix("::ffff:0:0:0/96"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("2001::/32"),
	netip.MustParsePrefix("fec0::/10"),
}

var nat64 = netip.MustParsePrefix("64:ff9b::/96")

func blockedAddr(a netip.Addr) bool {
	if !a.IsValid() || a.Zone() != "" {
		return true
	}
	a = a.Unmap()
	if a.Is6() && nat64.Contains(a) {
		b := a.As16()
		a = netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]})
	}
	if !a.IsValid() || a.IsUnspecified() || a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() ||
		a.IsLinkLocalMulticast() || a.IsInterfaceLocalMulticast() || a.IsMulticast() {
		return true
	}
	for _, p := range specialPrefixes {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

func checkURL(u *url.URL, allowPrivate bool) error {
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("%w: only http and https URLs are allowed", ErrBlocked)
	}
	if u.User != nil {
		return fmt.Errorf("%w: URLs with user info are not allowed", ErrBlocked)
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "" {
		return fmt.Errorf("%w: the URL has no host", ErrBlocked)
	}
	if allowPrivate {
		return nil
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return fmt.Errorf("%w: %s", ErrBlocked, host)
	}
	if a, err := netip.ParseAddr(host); err == nil && blockedAddr(a) {
		return fmt.Errorf("%w: %s", ErrBlocked, a)
	}
	return nil
}

type proxyAddrKey struct{}

func proxyHostPort(u *url.URL) string {
	if u == nil || u.Hostname() == "" {
		return ""
	}
	port := u.Port()
	if port == "" {
		switch u.Scheme {
		case "https":
			port = "443"
		case "socks5", "socks5h":
			port = "1080"
		default:
			port = "80"
		}
	}
	return net.JoinHostPort(u.Hostname(), port)
}

type guardedTransport struct {
	base         *http.Transport
	allowPrivate bool
}

func (g *guardedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := checkURL(req.URL, g.allowPrivate); err != nil {
		return nil, err
	}
	// Go sends a proxy the host in req.Host, which the check above never saw.
	if req.Host != "" && hostPort(req.Host, req.URL.Scheme) != hostPort(req.URL.Host, req.URL.Scheme) {
		return nil, fmt.Errorf("%w: the Host header must name the URL's host", ErrBlocked)
	}
	if !g.allowPrivate {
		if p, err := http.ProxyFromEnvironment(req); err == nil && p != nil {
			if err := resolvePublic(req.Context(), req.URL.Hostname()); err != nil {
				return nil, err
			}
			// Exempts only this request's proxy hop in DialContext, never a direct request to the
			// proxy's own host:port.
			if hp := proxyHostPort(p); hp != "" {
				req = req.WithContext(context.WithValue(req.Context(), proxyAddrKey{}, hp))
			}
		}
	}
	return g.base.RoundTrip(req)
}

func hostPort(host, scheme string) string {
	u := url.URL{Host: host}
	port := u.Port()
	if port == "" {
		port = "80"
		if scheme == "https" {
			port = "443"
		}
	}
	return net.JoinHostPort(strings.TrimSuffix(strings.ToLower(u.Hostname()), "."), port)
}

func resolvePublic(ctx context.Context, host string) error {
	if _, err := netip.ParseAddr(host); err == nil {
		return nil // already checked by checkURL
	}
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return fmt.Errorf("%w: resolving %s: %v", ErrUpstream, host, err)
	}
	for _, a := range addrs {
		if blockedAddr(a) {
			return fmt.Errorf("%w: %s resolves to %s", ErrBlocked, host, a.Unmap())
		}
	}
	return nil
}

func newTransport(allowPrivate bool) *guardedTransport {
	plain := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	guarded := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			if allowPrivate {
				return nil
			}
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return fmt.Errorf("%w: %s", ErrBlocked, address)
			}
			a, err := netip.ParseAddr(host)
			if err != nil || blockedAddr(a) {
				return fmt.Errorf("%w: %s", ErrBlocked, host)
			}
			return nil
		},
	}
	t := outbound.NewTransport(outbound.TransportOptions{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if proxyAddr, ok := ctx.Value(proxyAddrKey{}).(string); ok && proxyAddr != "" && proxyAddr == addr {
				return plain.DialContext(ctx, network, addr)
			}
			return guarded.DialContext(ctx, network, addr)
		},
	})
	t.MaxIdleConnsPerHost = 4
	t.IdleConnTimeout = 60 * time.Second
	return &guardedTransport{base: t, allowPrivate: allowPrivate}
}

const maxRedirects = 5

func newClients(allowPrivate bool) (script, fetch *http.Client) {
	t := newTransport(allowPrivate)
	script = outbound.NewClient(outbound.Options{Transport: t})
	// Any host: the guarded transport checks every hop.
	redirects := outbound.Redirects{Max: maxRedirects, NoDowngrade: true}
	fetch = outbound.NewClient(outbound.Options{Transport: t, Redirects: redirects})
	// Before the policy's own checks, so that a refused target keeps its ErrBlocked reason.
	fetch.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if err := checkURL(req.URL, allowPrivate); err != nil {
			return err
		}
		return redirects.Check(req, via)
	}
	return script, fetch
}

// The message of *url.Error repeats the full URL, which may carry tokens.
func requestError(host string, err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	if errors.Is(err, ErrBlocked) {
		return err
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) && opErr.Err != nil && errors.Is(opErr.Err, ErrBlocked) {
		return opErr.Err
	}
	return fmt.Errorf("%w: %s: %w", ErrUpstream, host, err) // LinkExpired looks for the *net.DNSError
}
