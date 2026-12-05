package ytdlp

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// Supported sites.
const (
	SiteYouTube    = "youtube"
	SiteBilibili   = "bilibili"
	SiteSoundCloud = "soundcloud"
)

// Sites lists the supported site ids in display order.
var Sites = []string{SiteYouTube, SiteBilibili, SiteSoundCloud}

// siteInfo describes what Rainy accepts and keeps for one site.
type siteInfo struct {
	// cookieDomain is the registrable domain whose cookies are kept; cookies for any other
	// domain are dropped before they are stored.
	cookieDomain string
	// loginCookies are cookie names that only exist while signed in.
	loginCookies []string
	// shareTarget names what the site's share links lead to, for errors.
	shareTarget string
}

var sites = map[string]siteInfo{
	SiteYouTube:    {cookieDomain: "youtube.com", loginCookies: []string{"SID", "__Secure-1PSID", "__Secure-3PSID", "SAPISID", "LOGIN_INFO"}},
	SiteBilibili:   {cookieDomain: "bilibili.com", loginCookies: []string{"SESSDATA"}, shareTarget: "a bilibili video"},
	SiteSoundCloud: {cookieDomain: "soundcloud.com", loginCookies: []string{"oauth_token"}, shareTarget: "a SoundCloud track or playlist"},
}

// ValidSite reports whether id is a supported site.
func ValidSite(id string) bool {
	_, ok := sites[id]
	return ok
}

// hostRule maps an accepted URL host to its site and to the host passed to yt-dlp ("" keeps
// it). Only exact hosts are accepted: yt-dlp runs without its generic extractor, and this
// list keeps it from being pointed at any other server (for example an internal address).
type hostRule struct{ site, host string }

var hosts = map[string]hostRule{
	"youtube.com":        {SiteYouTube, "www.youtube.com"},
	"www.youtube.com":    {SiteYouTube, ""},
	"m.youtube.com":      {SiteYouTube, "www.youtube.com"},
	"music.youtube.com":  {SiteYouTube, ""},
	"youtu.be":           {SiteYouTube, ""},
	"bilibili.com":       {SiteBilibili, "www.bilibili.com"},
	"www.bilibili.com":   {SiteBilibili, ""},
	"m.bilibili.com":     {SiteBilibili, "www.bilibili.com"}, // yt-dlp only matches www
	"space.bilibili.com": {SiteBilibili, ""},
	"soundcloud.com":     {SiteSoundCloud, ""},
	"www.soundcloud.com": {SiteSoundCloud, "soundcloud.com"},
	"m.soundcloud.com":   {SiteSoundCloud, "soundcloud.com"},
	"b23.tv":             {SiteBilibili, ""},
	"on.soundcloud.com":  {SiteSoundCloud, ""},
}

// shortLinkHosts serve share links that redirect to the site itself: bilibili's b23.tv and
// SoundCloud's on.soundcloud.com. yt-dlp has no extractor for them, so Rainy resolves the
// redirect itself (see Service.resolveShort).
var shortLinkHosts = map[string]bool{"b23.tv": true, "on.soundcloud.com": true}

// isShareParam reports a tracking parameter that SoundCloud adds to shared links ("si",
// "utm_*"); it identifies the share, not the track, so ParseURL drops it.
func isShareParam(name string) bool {
	return name == "si" || strings.HasPrefix(name, "utm_")
}

// maxURLLength bounds the accepted link.
const maxURLLength = 2048

// Target is a validated link.
type Target struct {
	Site string // SiteYouTube, SiteBilibili or SiteSoundCloud
	URL  string // normalized https URL
}

// Short reports whether the link is a share link that must be resolved first.
func (t Target) Short() bool {
	u, err := url.Parse(t.URL)
	return err == nil && shortLinkHosts[u.Host]
}

// urlInText finds the first http(s) URL in pasted text such as bilibili's share text
// "【Title】 https://b23.tv/AbCd".
var urlInText = regexp.MustCompile(`(?i)https?://[^\s"'<>，。、【】（）《》「」]+`)

// ParseURL validates a pasted YouTube, bilibili or SoundCloud link. It accepts share text
// that contains the link, adds a missing "https://", and rejects every host that is not on
// the list above, credentials, ports and schemes other than http(s). Errors wrap ErrInvalid.
func ParseURL(text string) (Target, error) {
	text = strings.TrimSpace(text)
	raw := urlInText.FindString(text)
	if raw == "" {
		if text == "" || strings.ContainsAny(text, " \t\r\n") || strings.Contains(text, "://") {
			return Target{}, fmt.Errorf("%w: paste a YouTube, bilibili or SoundCloud link", ErrInvalid)
		}
		raw = "https://" + text
	}
	if len(raw) > maxURLLength {
		return Target{}, fmt.Errorf("%w: the link is too long", ErrInvalid)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return Target{}, fmt.Errorf("%w: the link is not a valid URL", ErrInvalid)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && scheme != "http" {
		return Target{}, fmt.Errorf("%w: only http and https links are supported", ErrInvalid)
	}
	if u.User != nil {
		return Target{}, fmt.Errorf("%w: links with a user name or password are not supported", ErrInvalid)
	}
	if p := u.Port(); p != "" && p != "443" && p != "80" {
		return Target{}, fmt.Errorf("%w: links with a port are not supported", ErrInvalid)
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	rule, ok := hosts[host]
	if !ok {
		return Target{}, fmt.Errorf("%w: only YouTube, bilibili and SoundCloud links are supported", ErrInvalid)
	}
	if rule.host != "" {
		host = rule.host
	}
	u.Scheme, u.Host, u.Fragment, u.RawFragment = "https", host, "", ""
	if rule.site == SiteSoundCloud && u.RawQuery != "" {
		var keep []string
		for _, p := range strings.Split(u.RawQuery, "&") {
			name, _, _ := strings.Cut(p, "=")
			if n, err := url.QueryUnescape(name); err == nil && isShareParam(n) {
				continue
			}
			keep = append(keep, p)
		}
		u.RawQuery = strings.Join(keep, "&")
	}
	return Target{Site: rule.site, URL: u.String()}, nil
}
