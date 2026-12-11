// Package linkpreview fetches human-readable metadata for external links
// without executing page scripts. It is an infrastructure adapter behind
// repository.LinkPreviewer: the application never imports it directly.
package linkpreview

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

const (
	defaultMaxHTMLBytes  = 2 << 20 // 2 MiB
	defaultMaxImageBytes = 8 << 20 // 8 MiB
	defaultTimeout       = 8 * time.Second
)

var (
	titleRe = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	metaRe  = regexp.MustCompile(`(?is)<meta\b[^>]*>`)
	attrRe  = regexp.MustCompile(`(?is)([a-zA-Z_:][-a-zA-Z0-9_:.]*)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
)

// Option customizes a Previewer.
type Option func(*Previewer)

// WithAllowPrivate permits loopback/private targets. Tests use it with an
// httptest server; production must never enable it.
func WithAllowPrivate(allow bool) Option {
	return func(p *Previewer) { p.allowPrivate = allow }
}

// Previewer is the production adapter.
type Previewer struct {
	client       *http.Client
	allowPrivate bool
	maxHTML      int64
	maxImage     int64
}

var _ repository.LinkPreviewer = (*Previewer)(nil)

// New builds a previewer with SSRF protection, timeouts and size limits.
func New(opts ...Option) *Previewer {
	p := &Previewer{maxHTML: defaultMaxHTMLBytes, maxImage: defaultMaxImageBytes}
	for _, opt := range opts {
		opt(p)
	}
	dialer := &net.Dialer{Timeout: 4 * time.Second}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, _, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			if !p.allowPrivate {
				ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
				if err != nil {
					return nil, err
				}
				for _, ip := range ips {
					if !isPublicIP(ip.IP) {
						return nil, fmt.Errorf("linkpreview: refusing private address %s", ip.IP)
					}
				}
			}
			return dialer.DialContext(ctx, network, addr)
		},
	}
	p.client = &http.Client{
		Timeout:   defaultTimeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 4 {
				return errors.New("linkpreview: too many redirects")
			}
			return validateHTTPURL(req.URL.String())
		},
	}
	return p
}

// Preview fetches metadata and an optional preview image.
func (p *Previewer) Preview(ctx context.Context, rawURL string) (*repository.LinkPreview, error) {
	rawURL = strings.TrimSpace(rawURL)
	if err := validateHTTPURL(rawURL); err != nil {
		return nil, err
	}
	provider, geo := Detect(rawURL)
	if provider == domain.LinkProviderMaps {
		// Short map links redirect to the canonical URL that carries
		// coordinates. Resolving them is still a safe, guarded request.
		if geo == nil && isMapShortener(rawURL) {
			if final, err := p.resolve(ctx, rawURL); err == nil {
				if _, g := Detect(final); g != nil {
					geo = g
					rawURL = final
				}
			}
		}
		return &repository.LinkPreview{
			Provider: provider, URL: rawURL, Title: "Map location",
			SiteName: "Google Maps", Geo: geo,
		}, nil
	}

	body, finalURL, err := p.fetchHTML(ctx, rawURL)
	if err != nil {
		return nil, err
	}
	meta := parseHTMLMetadata(body, finalURL)
	out := &repository.LinkPreview{
		Provider:    provider,
		URL:         finalURL,
		Title:       meta.title,
		Description: meta.description,
		SiteName:    meta.siteName,
		Geo:         geo,
	}
	if out.Title == "" {
		out.Title = hostLabel(finalURL)
	}
	if out.SiteName == "" {
		out.SiteName = hostLabel(finalURL)
	}
	if meta.image != "" {
		if image, mime, err := p.fetchImage(ctx, meta.image); err == nil {
			out.Image = image
			out.ImageMIME = mime
		}
	}
	return out, nil
}

// Stub is the deterministic test provider. It never touches the network.
type Stub struct{}

var _ repository.LinkPreviewer = Stub{}

// Preview returns stable metadata and a 1×1 PNG preview for any valid URL.
func (Stub) Preview(_ context.Context, rawURL string) (*repository.LinkPreview, error) {
	if err := validateHTTPURL(rawURL); err != nil {
		return nil, err
	}
	provider, geo := Detect(rawURL)
	host := hostLabel(rawURL)
	return &repository.LinkPreview{
		Provider: provider, URL: rawURL, Title: "Preview of " + host,
		Description: "Deterministic link preview", SiteName: host, Geo: geo,
		Image: tinyPNG, ImageMIME: "image/png",
	}, nil
}

// Detect classifies a URL and extracts coordinates; it delegates to the pure
// domain rule so the application can use the same result without a fetcher.
func Detect(rawURL string) (domain.LinkProvider, *domain.GeoPoint) {
	return domain.ClassifyLink(rawURL)
}

type pageMeta struct {
	title, description, siteName, image string
}

func parseHTMLMetadata(body []byte, baseURL string) pageMeta {
	s := string(body)
	var out pageMeta
	fallbackTitle := ""
	if m := titleRe.FindStringSubmatch(s); m != nil {
		fallbackTitle = cleanText(m[1])
	}
	for _, tag := range metaRe.FindAllString(s, -1) {
		attrs := parseAttrs(tag)
		key := strings.ToLower(attrs["property"])
		if key == "" {
			key = strings.ToLower(attrs["name"])
		}
		value := cleanText(attrs["content"])
		if value == "" {
			continue
		}
		switch key {
		case "og:title", "twitter:title":
			if out.title == "" {
				out.title = value
			}
		case "og:description", "twitter:description", "description":
			if out.description == "" {
				out.description = value
			}
		case "og:site_name":
			out.siteName = value
		case "og:image", "og:image:url", "twitter:image":
			if out.image == "" {
				out.image = resolveURL(baseURL, value)
			}
		}
	}
	if out.title == "" {
		out.title = fallbackTitle
	}
	return out
}

func parseAttrs(tag string) map[string]string {
	out := map[string]string{}
	for _, m := range attrRe.FindAllStringSubmatch(tag, -1) {
		key := strings.ToLower(m[1])
		value := m[2]
		if value == "" {
			value = m[3]
		}
		if value == "" {
			value = m[4]
		}
		out[key] = html.UnescapeString(value)
	}
	return out
}

func cleanText(s string) string {
	s = html.UnescapeString(s)
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 400 {
		s = s[:400]
	}
	return s
}

func resolveURL(baseURL, ref string) string {
	base, err := url.Parse(baseURL)
	if err != nil {
		return ref
	}
	r, err := url.Parse(strings.TrimSpace(ref))
	if err != nil {
		return ""
	}
	return base.ResolveReference(r).String()
}

func (p *Previewer) fetchHTML(ctx context.Context, rawURL string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", "WorkOverlord-LinkPreview/1.0")
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.1")
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, "", fmt.Errorf("linkpreview: HTTP %d", resp.StatusCode)
	}
	body, err := readLimited(resp.Body, p.maxHTML)
	if err != nil {
		return nil, "", err
	}
	return body, resp.Request.URL.String(), nil
}

func (p *Previewer) resolve(ctx context.Context, rawURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "WorkOverlord-LinkPreview/1.0")
	resp, err := p.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	_, _ = io.CopyN(io.Discard, resp.Body, 4096)
	return resp.Request.URL.String(), nil
}

func (p *Previewer) fetchImage(ctx context.Context, rawURL string) ([]byte, string, error) {
	if err := validateHTTPURL(rawURL); err != nil {
		return nil, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", "WorkOverlord-LinkPreview/1.0")
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, "", fmt.Errorf("linkpreview: image HTTP %d", resp.StatusCode)
	}
	mime := strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0])
	if !safePreviewMIME(mime) {
		return nil, "", fmt.Errorf("linkpreview: preview is %q, not a safe image", mime)
	}
	data, err := readLimited(resp.Body, p.maxImage)
	if err != nil {
		return nil, "", err
	}
	return data, mime, nil
}

func safePreviewMIME(mime string) bool {
	switch mime {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "image/avif":
		return true
	}
	return false
}

func readLimited(r io.Reader, max int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > max {
		return nil, fmt.Errorf("linkpreview: response exceeds %d bytes", max)
	}
	return data, nil
}

func validateHTTPURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return fmt.Errorf("linkpreview: invalid URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("linkpreview: URL scheme must be http or https")
	}
	return nil
}

func hostLabel(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return raw
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

func isMapShortener(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "maps.app.goo.gl" || (host == "goo.gl" && strings.HasPrefix(u.Path, "/maps"))
}

func isPublicIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	return !(ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast())
}

// TinyPNG returns the deterministic 1×1 preview used by Stub.
func TinyPNG() []byte { return append([]byte(nil), tinyPNG...) }

var tinyPNG = []byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
	0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
	0x89, 0x00, 0x00, 0x00, 0x0a, 0x49, 0x44, 0x41,
	0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
	0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00,
	0x00, 0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae,
	0x42, 0x60, 0x82,
}
