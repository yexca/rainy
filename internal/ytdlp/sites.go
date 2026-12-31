package ytdlp

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

const (
	SiteYouTube    = "youtube"
	SiteBilibili   = "bilibili"
	SiteSoundCloud = "soundcloud"
)

var Sites = []string{SiteYouTube, SiteBilibili, SiteSoundCloud}

type siteInfo struct {
	cookieDomain string
	loginCookies []string
	shareTarget  string
}

var sites = map[string]siteInfo{
	SiteYouTube:    {cookieDomain: "youtube.com", loginCookies: []string{"SID", "__Secure-1PSID", "__Secure-3PSID", "SAPISID", "LOGIN_INFO"}},
	SiteBilibili:   {cookieDomain: "bilibili.com", loginCookies: []string{"SESSDATA"}, shareTarget: "a bilibili video"},
	SiteSoundCloud: {cookieDomain: "soundcloud.com", loginCookies: []string{"oauth_token"}, shareTarget: "a SoundCloud track or playlist"},
}

func ValidSite(id string) bool {
	_, ok := sites[id]
	return ok
}

// Exact hosts only: yt-dlp fetches whatever this list lets through.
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

var shortLinkHosts = map[string]bool{"b23.tv": true, "on.soundcloud.com": true}

func isShareParam(name string) bool {
	return name == "si" || strings.HasPrefix(name, "utm_")
}

const maxURLLength = 2048

type Target struct {
	Site string
	URL  string
}

func (t Target) Short() bool {
	u, err := url.Parse(t.URL)
	return err == nil && shortLinkHosts[u.Host]
}

var urlInText = regexp.MustCompile(`(?i)https?://[^\s"'<>，。、【】（）《》「」]+`)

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
