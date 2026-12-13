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

// Outbound requests on behalf of source scripts (and downloads of the links they return) may
// reach public internet addresses only. The check runs twice: on the URL before a request
// (IP literals, "localhost") and on every address actually dialled (after DNS resolution,
// so rebinding a public name to a private address does not help). Requests through an
// HTTP(S)_PROXY resolve the target first, because the proxy does the dialling.

// v4Prefix builds an IPv4 prefix (written as bytes, like the rest of the code base).
func v4Prefix(a, b, c, d byte, bits int) netip.Prefix {
	return netip.PrefixFrom(netip.AddrFrom4([4]byte{a, b, c, d}), bits)
}

// specialPrefixes are IPv4/IPv6 ranges that are not public unicast addresses and that
// netip.Addr's predicates do not cover.
var specialPrefixes = []netip.Prefix{
	v4Prefix(0, 0, 0, 0, 8),                  // "this" network
	v4Prefix(100, 64, 0, 0, 10),              // carrier-grade NAT
	v4Prefix(192, 0, 0, 0, 24),               // IETF protocol assignments
	v4Prefix(192, 0, 2, 0, 24),               // documentation (TEST-NET-1)
	v4Prefix(198, 18, 0, 0, 15),              // benchmarking
	v4Prefix(198, 51, 100, 0, 24),            // documentation (TEST-NET-2)
	v4Prefix(203, 0, 113, 0, 24),             // documentation (TEST-NET-3)
	v4Prefix(240, 0, 0, 0, 4),                // reserved, broadcast
	netip.MustParsePrefix("64:ff9b:1::/48"),  // local-use NAT64
	netip.MustParsePrefix("100::/64"),        // discard
	netip.MustParsePrefix("2001:db8::/32"),   // documentation
	netip.MustParsePrefix("::/96"),           // deprecated IPv4-compatible IPv6
	netip.MustParsePrefix("::ffff:0:0:0/96"), // IPv4-translated
	netip.MustParsePrefix("2002::/16"),       // 6to4
	netip.MustParsePrefix("2001::/32"),       // Teredo
	netip.MustParsePrefix("fec0::/10"),       // deprecated site-local IPv6
}

// nat64 is the well-known NAT64 prefix; the embedded IPv4 address is checked instead.
var nat64 = netip.MustParsePrefix("64:ff9b::/96")

// blockedAddr reports whether a is not a public unicast address.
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

// checkURL validates a request URL: http(s), a host, no user info, and not a blocked IP
// literal or localhost name.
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

// proxyHostPort returns host:port for a proxy URL returned by http.ProxyFromEnvironment.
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

// guardedTransport checks every request (including each redirect hop) before sending it.
type guardedTransport struct {
	base         *http.Transport
	allowPrivate bool
}

func (g *guardedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := checkURL(req.URL, g.allowPrivate); err != nil {
		return nil, err
	}
	// Through an HTTP proxy, Go writes the request target from req.Host (a script's Host
	// header), so the proxy would fetch a host these checks never saw.
	if req.Host != "" && hostPort(req.Host, req.URL.Scheme) != hostPort(req.URL.Host, req.URL.Scheme) {
		return nil, fmt.Errorf("%w: the Host header must name the URL's host", ErrBlocked)
	}
	if !g.allowPrivate {
		if p, err := http.ProxyFromEnvironment(req); err == nil && p != nil {
			if err := resolvePublic(req.Context(), req.URL.Hostname()); err != nil {
				return nil, err
			}
			// Mark this request's context with the exact proxy address so DialContext
			// only skips the private-address guard when dialling that proxy hop — never
			// for a direct request targeting the proxy host:port.
			if hp := proxyHostPort(p); hp != "" {
				req = req.WithContext(context.WithValue(req.Context(), proxyAddrKey{}, hp))
			}
		}
	}
	return g.base.RoundTrip(req)
}

// hostPort returns a URL host or Host header value as a lower-case host:port, with the
// scheme's default port when it names none.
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

// resolvePublic fails when host resolves to any blocked address.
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

// newTransport returns a transport whose connections go to public addresses only (or to
// the configured proxy when the request actually routes through it).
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

// maxRedirects bounds redirects followed by fetch clients.
const maxRedirects = 5

// newClients returns the client for lx.request (redirects are returned to the script, like
// lx-music's needle client does) and the client for fetching script and audio URLs
// (following up to maxRedirects redirects, each one checked again without HTTPS downgrades).
func newClients(allowPrivate bool) (script, fetch *http.Client) {
	t := newTransport(allowPrivate)
	script = outbound.NewClient(outbound.Options{Transport: t})
	// Any host, no HTTPS→HTTP downgrade: the guarded transport checks every hop's URL and dialled address.
	redirects := outbound.Redirects{Max: maxRedirects, NoDowngrade: true}
	fetch = outbound.NewClient(outbound.Options{Transport: t, Redirects: redirects})
	// A redirect target is checked like any request URL before the policy's own target
	// checks, so a refused one is ErrBlocked with its reason (a 400 for script links), not
	// a refused redirect (an upstream error).
	fetch.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if err := checkURL(req.URL, allowPrivate); err != nil {
			return err
		}
		return redirects.Check(req, via)
	}
	return script, fetch
}

// requestError removes the *url.Error wrapper (its message repeats the full URL, which may
// carry tokens) and names the host instead.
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
	return fmt.Errorf("%w: %s: %w", ErrUpstream, host, err) // keeps *net.DNSError & co. inspectable
}
