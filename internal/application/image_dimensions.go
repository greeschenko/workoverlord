package application

import (
	"bytes"
	"image"

	// Register the stdlib decoders so image.DecodeConfig can read pixel
	// dimensions from the upload head. WebP has no stdlib decoder and is
	// deliberately not covered: those attachments keep 0×0 dimensions and the
	// client derives the aspect ratio from the thumbnail it decodes.
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
)

// dimensionProbeBytes bounds how much of an upload is buffered to read image
// headers before streaming the same bytes through the scrubber. 1 MiB covers
// camera JPEGs whose SOF follows large APP segments (e.g. ICC profiles).
const dimensionProbeBytes = 1 << 20

// imageDimensions reads pixel dimensions from the head of an upload. Unknown
// or non-image content yields 0×0 — dimensions are render metadata, never a
// reason to reject a file.
func imageDimensions(head []byte) (int, int) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(head))
	if err != nil {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}
