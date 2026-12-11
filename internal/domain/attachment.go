package domain

import (
	"encoding/hex"
	"fmt"
	"math"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// AttachmentKind distinguishes local bytes from references and generated
// drawings. File and drawing rows own a content-addressed blob; links own only
// metadata (and optionally a cached preview image).
type AttachmentKind string

const (
	AttachmentKindFile    AttachmentKind = "file"
	AttachmentKindLink    AttachmentKind = "link"
	AttachmentKindDrawing AttachmentKind = "drawing"
)

func (k AttachmentKind) Valid() bool {
	switch k {
	case AttachmentKindFile, AttachmentKindLink, AttachmentKindDrawing:
		return true
	}
	return false
}

// LinkProvider is the recognized origin of a link attachment. Generic covers
// every other http(s) URL.
type LinkProvider string

const (
	LinkProviderYouTube LinkProvider = "youtube"
	LinkProviderMaps    LinkProvider = "maps"
	LinkProviderGeneric LinkProvider = "generic"
)

func (p LinkProvider) Valid() bool {
	switch p {
	case LinkProviderYouTube, LinkProviderMaps, LinkProviderGeneric:
		return true
	}
	return false
}

// GeoPoint is a map location extracted from a link. Zoom 0 means unspecified.
type GeoPoint struct {
	Lat  float64 `json:"lat"`
	Lng  float64 `json:"lng"`
	Zoom int     `json:"zoom,omitempty"`
}

// Attachment is a payload attached to a note: a local file/drawing whose bytes
// live in a content-addressed BlobStore, or an external link with cached
// metadata. Only metadata lives in this aggregate.
type Attachment struct {
	ID         string         `json:"id"`
	NoteID     string         `json:"note_id"`
	Kind       AttachmentKind `json:"kind"`
	Filename   string         `json:"filename"`    // safe basename only
	MIME       string         `json:"mime"`        // e.g. image/png; defaults to application/octet-stream
	Size       int64          `json:"size"`        // bytes; 0 for links
	Checksum   string         `json:"checksum"`    // SHA-256 hex digest of the content
	StorageKey string         `json:"storage_key"` // content-addressed blob key (== Checksum)
	Privacy    PrivacyScope   `json:"privacy"`     // inherited from the note at upload time
	Scrubbed   bool           `json:"scrubbed"`    // bytes passed through the media scrubber before storage (Stage 8); false = pass-through format or pre-Stage-8 upload
	Width      int            `json:"width"`       // pixel width for images; 0 = unknown or not an image
	Height     int            `json:"height"`      // pixel height for images; 0 = unknown or not an image

	// Link fields (Kind == AttachmentLink).
	URL         string       `json:"url,omitempty"`
	Provider    LinkProvider `json:"provider,omitempty"`
	Title       string       `json:"title,omitempty"`
	Description string       `json:"description,omitempty"`
	SiteName    string       `json:"site_name,omitempty"`
	PreviewKey  string       `json:"preview_key,omitempty"`
	PreviewMIME string       `json:"preview_mime,omitempty"`
	Geo         *GeoPoint    `json:"geo,omitempty"`

	// Drawing fields (Kind == AttachmentDrawing). SourceKey points at the
	// editable strokes JSON; empty means a flattened image only.
	SourceKey  string `json:"source_key,omitempty"`
	SourceMIME string `json:"source_mime,omitempty"`

	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	DeletedAt *time.Time `json:"deleted_at,omitempty"` // soft delete; blobs survive for GC later
}

// NewAttachment builds and validates an attachment. The empty MIME means
// application/octet-stream. StorageKey must equal Checksum: attachments are
// content-addressed so deduplication is structural.
func NewAttachment(id, noteID, filename, mime string, size int64, checksum, storageKey string, privacy PrivacyScope) (*Attachment, error) {
	if id == "" || noteID == "" {
		return nil, fmt.Errorf("%w: id and note_id are required", ErrInvalidAttachment)
	}
	if err := ValidateFilename(filename); err != nil {
		return nil, err
	}
	if size < 0 {
		return nil, fmt.Errorf("%w: size cannot be negative, got %d", ErrInvalidAttachment, size)
	}
	if !isSHA256Hex(checksum) {
		return nil, fmt.Errorf("%w: checksum must be a SHA-256 hex digest", ErrInvalidAttachment)
	}
	if storageKey != checksum {
		return nil, fmt.Errorf("%w: storage key must equal content checksum", ErrInvalidAttachment)
	}
	if !privacy.Valid() {
		return nil, fmt.Errorf("%w: %q", ErrInvalidPrivacy, privacy)
	}
	if mime == "" {
		mime = "application/octet-stream"
	}
	now := time.Now().UTC()
	return &Attachment{
		ID: id, NoteID: noteID, Kind: AttachmentKindFile, Filename: filename,
		MIME: mime, Size: size, Checksum: checksum, StorageKey: storageKey,
		Privacy: privacy, CreatedAt: now, UpdatedAt: now,
	}, nil
}

// NewLinkAttachment builds an external reference. The safe filename is derived
// from the provider; the human-readable label is Title (or the URL).
func NewLinkAttachment(id, noteID string, provider LinkProvider, rawURL, title, description, siteName string, privacy PrivacyScope) (*Attachment, error) {
	if id == "" || noteID == "" {
		return nil, fmt.Errorf("%w: id and note_id are required", ErrInvalidAttachment)
	}
	if !provider.Valid() {
		return nil, fmt.Errorf("%w: unknown link provider %q", ErrInvalidAttachment, provider)
	}
	if !privacy.Valid() {
		return nil, fmt.Errorf("%w: %q", ErrInvalidPrivacy, privacy)
	}
	now := time.Now().UTC()
	a := &Attachment{
		ID: id, NoteID: noteID, Kind: AttachmentKindLink,
		Filename: "link-" + string(provider) + ".url", MIME: "text/uri-list",
		Privacy: privacy, URL: strings.TrimSpace(rawURL), Provider: provider,
		Title: strings.TrimSpace(title), Description: strings.TrimSpace(description),
		SiteName: strings.TrimSpace(siteName), CreatedAt: now, UpdatedAt: now,
	}
	if err := a.Validate(); err != nil {
		return nil, err
	}
	return a, nil
}

// NewDrawingAttachment builds an editable drawing: a rendered PNG plus the
// stroke source JSON. sourceKey may be empty for a flattened image.
func NewDrawingAttachment(id, noteID, filename string, size int64, pngKey, sourceKey string, privacy PrivacyScope) (*Attachment, error) {
	if id == "" || noteID == "" {
		return nil, fmt.Errorf("%w: id and note_id are required", ErrInvalidAttachment)
	}
	if err := ValidateFilename(filename); err != nil {
		return nil, err
	}
	if size < 0 {
		return nil, fmt.Errorf("%w: size cannot be negative, got %d", ErrInvalidAttachment, size)
	}
	if !isSHA256Hex(pngKey) {
		return nil, fmt.Errorf("%w: drawing key must be a SHA-256 hex digest", ErrInvalidAttachment)
	}
	if sourceKey != "" && !isSHA256Hex(sourceKey) {
		return nil, fmt.Errorf("%w: source key must be a SHA-256 hex digest", ErrInvalidAttachment)
	}
	if !privacy.Valid() {
		return nil, fmt.Errorf("%w: %q", ErrInvalidPrivacy, privacy)
	}
	now := time.Now().UTC()
	a := &Attachment{
		ID: id, NoteID: noteID, Kind: AttachmentKindDrawing,
		Filename: filename, MIME: "image/png", Size: size,
		Checksum: pngKey, StorageKey: pngKey, Privacy: privacy,
		SourceKey: sourceKey, SourceMIME: "application/json",
		CreatedAt: now, UpdatedAt: now,
	}
	if sourceKey == "" {
		a.SourceMIME = ""
	}
	if err := a.Validate(); err != nil {
		return nil, err
	}
	return a, nil
}

// Validate enforces the attachment invariants:
//   - ids present, safe basename filename, non-negative size
//   - checksum is a SHA-256 hex digest and equals the storage key
//   - known privacy scope, non-zero timestamps
func (a *Attachment) Validate() error {
	if a.ID == "" || a.NoteID == "" {
		return fmt.Errorf("%w: id and note_id are required", ErrInvalidAttachment)
	}
	if a.Kind == "" {
		a.Kind = AttachmentKindFile // pre-Stage-32 rows
	}
	if !a.Kind.Valid() {
		return fmt.Errorf("%w: unknown kind %q", ErrInvalidAttachment, a.Kind)
	}
	if err := ValidateFilename(a.Filename); err != nil {
		return err
	}
	if a.Size < 0 {
		return fmt.Errorf("%w: size cannot be negative, got %d", ErrInvalidAttachment, a.Size)
	}
	if a.Width < 0 || a.Height < 0 {
		return fmt.Errorf("%w: dimensions cannot be negative, got %d×%d", ErrInvalidAttachment, a.Width, a.Height)
	}
	if !a.Privacy.Valid() {
		return fmt.Errorf("%w: %q", ErrInvalidPrivacy, a.Privacy)
	}
	switch a.Kind {
	case AttachmentKindFile:
		if err := a.validateBlob(); err != nil {
			return err
		}
		if a.URL != "" || a.Provider != "" || a.PreviewKey != "" || a.SourceKey != "" || a.Geo != nil {
			return fmt.Errorf("%w: file attachments cannot carry link/drawing metadata", ErrInvalidAttachment)
		}
	case AttachmentKindDrawing:
		if err := a.validateBlob(); err != nil {
			return err
		}
		if a.MIME != "image/png" {
			return fmt.Errorf("%w: drawings must be image/png", ErrInvalidAttachment)
		}
		if a.URL != "" || a.Provider != "" || a.PreviewKey != "" || a.Geo != nil {
			return fmt.Errorf("%w: drawings cannot carry link metadata", ErrInvalidAttachment)
		}
		if a.SourceKey != "" {
			if !isSHA256Hex(a.SourceKey) {
				return fmt.Errorf("%w: source key must be a SHA-256 hex digest", ErrInvalidAttachment)
			}
			if a.SourceMIME == "" {
				return fmt.Errorf("%w: source MIME is required with a source key", ErrInvalidAttachment)
			}
		} else if a.SourceMIME != "" {
			return fmt.Errorf("%w: source MIME without a source key", ErrInvalidAttachment)
		}
	case AttachmentKindLink:
		if a.Checksum != "" || a.StorageKey != "" || a.Size != 0 || a.Scrubbed || a.Width != 0 || a.Height != 0 {
			return fmt.Errorf("%w: link attachments cannot carry blob fields", ErrInvalidAttachment)
		}
		if err := validateHTTPURL(a.URL); err != nil {
			return err
		}
		if !a.Provider.Valid() {
			return fmt.Errorf("%w: unknown link provider %q", ErrInvalidAttachment, a.Provider)
		}
		if a.PreviewKey != "" {
			if !isSHA256Hex(a.PreviewKey) {
				return fmt.Errorf("%w: preview key must be a SHA-256 hex digest", ErrInvalidAttachment)
			}
			if !safePreviewMIME(a.PreviewMIME) {
				return fmt.Errorf("%w: preview MIME must be a raster image", ErrInvalidAttachment)
			}
		} else if a.PreviewMIME != "" {
			return fmt.Errorf("%w: preview MIME without a preview key", ErrInvalidAttachment)
		}
		if a.SourceKey != "" || a.SourceMIME != "" {
			return fmt.Errorf("%w: links cannot carry drawing source", ErrInvalidAttachment)
		}
		if a.Geo != nil {
			if err := a.Geo.Validate(); err != nil {
				return err
			}
		}
	}
	if a.MIME == "" {
		a.MIME = "application/octet-stream"
	}
	if a.CreatedAt.IsZero() || a.UpdatedAt.IsZero() {
		return fmt.Errorf("%w: timestamps must be set", ErrInvalidAttachment)
	}
	return nil
}

func (a *Attachment) validateBlob() error {
	if a.Size < 0 {
		return fmt.Errorf("%w: size cannot be negative, got %d", ErrInvalidAttachment, a.Size)
	}
	if !isSHA256Hex(a.Checksum) {
		return fmt.Errorf("%w: checksum must be a SHA-256 hex digest", ErrInvalidAttachment)
	}
	if a.Checksum != a.StorageKey {
		return fmt.Errorf("%w: storage key must equal content checksum", ErrInvalidAttachment)
	}
	return nil
}

var (
	googleAtRe    = regexp.MustCompile(`@(-?\d{1,3}(?:\.\d+)?),(-?\d{1,3}(?:\.\d+)?)(?:,([0-9.]+)z)?`)
	googleDataRe  = regexp.MustCompile(`!3d(-?\d{1,3}(?:\.\d+)?)!4d(-?\d{1,3}(?:\.\d+)?)`)
	googlePlaceRe = regexp.MustCompile(`/place/(-?\d{1,3}(?:\.\d+)?),(-?\d{1,3}(?:\.\d+)?)`)
	osmMapRe      = regexp.MustCompile(`#map=(\d{1,2})/(-?\d{1,3}(?:\.\d+)?)/(-?\d{1,3}(?:\.\d+)?)`)
)

// ClassifyLink recognizes YouTube and map URLs and extracts coordinates from
// common Google Maps/OpenStreetMap shapes. It is pure: no network access, so
// it also works for cloud-forbidden notes where previews are disabled.
func ClassifyLink(rawURL string) (LinkProvider, *GeoPoint) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return LinkProviderGeneric, nil
	}
	host := strings.ToLower(u.Hostname())
	path := strings.ToLower(u.Path)
	switch {
	case host == "youtu.be" || strings.HasSuffix(host, "youtube.com") ||
		strings.HasSuffix(host, "youtube-nocookie.com"):
		return LinkProviderYouTube, nil
	case host == "maps.google.com" || host == "maps.app.goo.gl" ||
		(host == "www.google.com" || host == "google.com") && strings.HasPrefix(path, "/maps"):
		return LinkProviderMaps, extractGeo(u)
	case host == "goo.gl" && strings.HasPrefix(path, "/maps"):
		return LinkProviderMaps, extractGeo(u)
	case host == "openstreetmap.org" || strings.HasSuffix(host, ".openstreetmap.org"):
		return LinkProviderMaps, extractGeo(u)
	}
	return LinkProviderGeneric, nil
}

func extractGeo(u *url.URL) *GeoPoint {
	raw := u.String()
	if m := googleAtRe.FindStringSubmatch(raw); m != nil {
		return geoFrom(m[1], m[2], m[3])
	}
	if m := googleDataRe.FindStringSubmatch(raw); m != nil {
		return geoFrom(m[1], m[2], "")
	}
	if m := googlePlaceRe.FindStringSubmatch(u.Path); m != nil {
		return geoFrom(m[1], m[2], "")
	}
	q := u.Query()
	if v := q.Get("q"); v != "" {
		parts := strings.Split(strings.TrimPrefix(v, "loc:"), ",")
		if len(parts) >= 2 {
			if g := geoFrom(parts[0], parts[1], ""); g != nil {
				return g
			}
		}
	}
	if v := q.Get("ll"); v != "" {
		parts := strings.Split(v, ",")
		if len(parts) >= 2 {
			if g := geoFrom(parts[0], parts[1], ""); g != nil {
				return g
			}
		}
	}
	mlat, mlon := q.Get("mlat"), q.Get("mlon")
	if mlat != "" && mlon != "" {
		return geoFrom(mlat, mlon, "")
	}
	if m := osmMapRe.FindStringSubmatch(u.Fragment); m != nil {
		return geoFrom(m[2], m[3], m[1])
	}
	if m := osmMapRe.FindStringSubmatch(raw); m != nil {
		return geoFrom(m[2], m[3], m[1])
	}
	return nil
}

func geoFrom(latRaw, lngRaw, zoomRaw string) *GeoPoint {
	lat, err1 := strconv.ParseFloat(latRaw, 64)
	lng, err2 := strconv.ParseFloat(lngRaw, 64)
	if err1 != nil || err2 != nil {
		return nil
	}
	g := &GeoPoint{Lat: lat, Lng: lng}
	if zoomRaw != "" {
		if z, err := strconv.ParseFloat(zoomRaw, 64); err == nil {
			g.Zoom = int(z)
		}
	}
	if g.Validate() != nil {
		return nil
	}
	return g
}

// Validate checks a geographic point extracted from a map link.
func (g *GeoPoint) Validate() error {
	if math.IsNaN(g.Lat) || math.IsNaN(g.Lng) || math.IsInf(g.Lat, 0) || math.IsInf(g.Lng, 0) {
		return fmt.Errorf("%w: coordinates must be finite", ErrInvalidAttachment)
	}
	if g.Lat < -90 || g.Lat > 90 || g.Lng < -180 || g.Lng > 180 {
		return fmt.Errorf("%w: coordinates out of range", ErrInvalidAttachment)
	}
	if g.Zoom < 0 || g.Zoom > 21 {
		return fmt.Errorf("%w: zoom out of range", ErrInvalidAttachment)
	}
	return nil
}

func safePreviewMIME(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "image/avif":
		return true
	}
	return false
}

func validateHTTPURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return fmt.Errorf("%w: invalid URL", ErrInvalidAttachment)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("%w: URL scheme must be http or https", ErrInvalidAttachment)
	}
	return nil
}

// IsDeleted reports whether the attachment is soft-deleted.
func (a *Attachment) IsDeleted() bool { return a.DeletedAt != nil }

// Touch updates UpdatedAt. Called by every mutating operation.
func (a *Attachment) Touch(t time.Time) { a.UpdatedAt = t }

// SoftDelete marks the attachment deleted. The blob bytes are intentionally
// kept: garbage collection runs later and needs reference counting.
func (a *Attachment) SoftDelete(t time.Time) {
	a.DeletedAt = &t
	a.Touch(t)
}

// ValidateFilename rejects anything that is not a plain file basename:
// path separators, NUL bytes, "." / ".." and dotfiles. Client-provided file
// names are never trusted to be used as a path.
func ValidateFilename(name string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("%w: filename is required", ErrInvalidAttachment)
	}
	if name == "." || name == ".." || strings.HasPrefix(name, ".") {
		return fmt.Errorf("%w: %q", ErrUnsafeFilename, name)
	}
	if strings.ContainsRune(name, 0) || strings.ContainsRune(name, '\\') || name != path.Base(name) {
		return fmt.Errorf("%w: %q", ErrUnsafeFilename, name)
	}
	return nil
}

// isSHA256Hex reports whether s is a lowercase hex digest of 32 bytes.
func isSHA256Hex(s string) bool {
	if len(s) != 64 {
		return false
	}
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 32 {
		return false
	}
	// Either decode succeeded with the right length. hex.DecodeString
	// rejects uppercase and non-hex characters.
	return true
}
