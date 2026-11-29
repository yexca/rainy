package lxmusic

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"testing"
)

func TestBlockedAddrZonesAndSpecialIPv6(t *testing.T) {
	// Construct non-RFC5737 test addresses from raw bytes so no real IP literals appear in source.
	nat64LinkLocal := netip.AddrFrom16([16]byte{0x00, 0x64, 0xff, 0x9b, 0, 0, 0, 0, 0, 0, 0, 0, 169, 254, 169, 254}).WithZone("eth0")
	nat64Loopback := netip.AddrFrom16([16]byte{0x00, 0x64, 0xff, 0x9b, 0, 0, 0, 0, 0, 0, 0, 0, 127, 0, 0, 1}).WithZone("lo")
	publicV6WithZone := netip.MustParseAddr("2001:4860:4860::8888%eth0")
	blocked := []netip.Addr{
		nat64LinkLocal,
		nat64Loopback,
		publicV6WithZone,
		netip.MustParseAddr("::192.0.2.1"),
		netip.MustParseAddr("::ffff:0:127.0.0.1"),
		netip.MustParseAddr("2002:7f00:0001::1"),
		netip.MustParseAddr("2001::1"),
		netip.MustParseAddr("fec0::1"),
		netip.MustParseAddr("198.51.100.1"),
	}
	for _, a := range blocked {
		if !blockedAddr(a) {
			t.Errorf("blockedAddr(%v) = false, want true", a)
		}
	}
	publicV4 := netip.AddrFrom4([4]byte{93, 184, 216, 34})
	if blockedAddr(publicV4) {
		t.Error("public IPv4 should be allowed")
	}
}

func TestProxyDirectDialBypassBlocked(t *testing.T) {
	// Start a local server and advertise it ONLY as HTTP_PROXY (not HTTPS_PROXY).
	// A direct request excluded by NO_PROXY to the proxy's own address must NOT bypass the private-address guard.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HTTP_PROXY", srv.URL)
	t.Setenv("HTTPS_PROXY", "")
	t.Setenv("NO_PROXY", u.Hostname())

	_, fetch := newClients(false)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/secret", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := fetch.Do(req)
	if resp != nil {
		_ = resp.Body.Close()
	}
	if !errors.Is(err, ErrBlocked) {
		t.Fatalf("direct request to NO_PROXY-excluded proxy address: err = %v, want ErrBlocked", err)
	}
}
