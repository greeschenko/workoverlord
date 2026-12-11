package repository

import (
	"context"

	"workoverlord/internal/domain"
)

// LinkPreview is the metadata a provider-independent fetcher can extract from
// an external URL. Image bytes are optional; when present the application
// stores them in the BlobStore and keeps only the content address.
type LinkPreview struct {
	Provider    domain.LinkProvider
	URL         string // final URL after redirects
	Title       string
	Description string
	SiteName    string
	Geo         *domain.GeoPoint
	Image       []byte
	ImageMIME   string
}

// LinkPreviewer fetches link metadata (OpenGraph/oEmbed-ish) without executing
// page scripts. Implementations must enforce their own SSRF, timeout and size
// limits; the application treats failures as "no preview" and still creates
// the link.
type LinkPreviewer interface {
	Preview(ctx context.Context, rawURL string) (*LinkPreview, error)
}
