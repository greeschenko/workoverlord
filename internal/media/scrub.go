// Package media removes identifying metadata from image uploads before they
// reach the blob store, so GPS coordinates and camera fingerprints die at the
// ingestion boundary instead of living forever in BLOB_DIR.
//
// Design decisions (Stage 8):
//   - Scrub is a streaming transform: constant memory, no re-encode, no new
//     dependencies. It walks only formats the standard library cannot parse
//     for us: JPEG, PNG and WebP, chosen by magic bytes — never by the
//     client-supplied MIME type.
//   - Allow-list, not block-list: a segment survives only when it is needed
//     to render the image correctly (structural markers, ICC profiles, JFIF,
//     and Orientation so photos keep rotating). Everything else is dropped —
//     unknown chunks included.
//   - Fail closed: content that sniffs as a supported format but cannot be
//     walked safely (truncated, broken lengths) is rejected with ErrMalformed
//     rather than stored unscrubbed. A malformed Exif payload inside a sound
//     container is the one exception: the whole segment is dropped, which is
//     privacy-safe and keeps the upload usable.
//   - Everything else — HEIC, video, audio, text — passes through byte for
//     byte with scrubbed=false; those formats are documented as not covered.
package media

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// ErrMalformed reports content that sniffed as a supported image format but
// could not be walked safely. The application maps it to invalid_attachment:
// the upload is rejected, never stored unscrubbed.
var ErrMalformed = errors.New("media: malformed image content")

var pngSig = []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}

// allowedPNGChunks is the render-critical PNG allow-list. Private and
// informational chunks (tEXt, zTXt, iTXt, eXIf, tIME, hIST, …) are not on it
// and never will be: unknown means dropped.
var allowedPNGChunks = map[string]bool{
	"IHDR": true, "PLTE": true, "IDAT": true, "IEND": true,
	"tRNS": true, "gAMA": true, "cHRM": true, "sRGB": true,
	"iCCP": true, "sBIT": true, "bKGD": true, "pHYs": true,
}

// allowedWebPChunks is the render-critical RIFF/WEBP allow-list: the image
// formats themselves plus animation containers. EXIF and XMP chunks — the
// privacy leak — are dropped.
var allowedWebPChunks = map[string]bool{
	"VP8 ": true, "VP8L": true, "VP8X": true, "ALPH": true,
	"ANIM": true, "ANMF": true, "ICCP": true, "FCRP": true,
}

// Scrub returns a reader yielding the content of r with identifying metadata
// removed for the formats media knows how to walk (JPEG, PNG, WebP — sniffed
// from magic bytes). For any other content the bytes pass through unchanged
// and scrubbed=false.
//
// Scrub itself never fails: structural errors surface while reading, wrapped
// in ErrMalformed, which aborts the upload through the blob store's
// write-to-temp-and-rename (no partial blob is ever committed).
func Scrub(r io.Reader) (io.Reader, bool) {
	br := bufio.NewReader(r)
	head, _ := br.Peek(12)
	switch {
	case isJPEG(head):
		return &jpegScrubber{br: br}, true
	case isPNG(head):
		return &pngScrubber{br: br}, true
	case isWebP(head):
		return &riffScrubber{br: br, hdr: append([]byte{}, head...)}, true
	}
	return br, false
}

func isJPEG(b []byte) bool {
	return len(b) >= 3 && b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF
}

func isPNG(b []byte) bool {
	return len(b) >= 8 && bytes.Equal(b[:8], pngSig)
}

func isWebP(b []byte) bool {
	return len(b) >= 12 && bytes.Equal(b[:4], []byte("RIFF")) && bytes.Equal(b[8:12], []byte("WEBP"))
}

// structuralErr maps a short read inside a recognized format to
// ErrMalformed; genuine I/O failures pass through untouched.
func structuralErr(err error, what string) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return fmt.Errorf("%w: truncated %s", ErrMalformed, what)
	}
	return err
}

// ---- JPEG -----------------------------------------------------------------

// jpegScrubber walks JPEG markers, keeping only allow-listed segments and
// rebuilding Exif down to Orientation alone. After SOS the remainder is scan
// data — all metadata decisions are already made — so it is copied verbatim.
type jpegScrubber struct {
	br      *bufio.Reader
	out     bytes.Buffer
	started bool
	raw     bool // inside entropy-coded scan: stream through
	done    bool
}

func (j *jpegScrubber) Read(p []byte) (int, error) {
	for j.out.Len() == 0 && !j.raw && !j.done {
		if err := j.advance(); err != nil {
			return 0, err
		}
	}
	if j.out.Len() > 0 {
		return j.out.Read(p)
	}
	if j.raw {
		return j.br.Read(p) // scan runs to EOF; truncation here is accepted
	}
	return 0, io.EOF
}

func (j *jpegScrubber) advance() error {
	if !j.started {
		// SOI was confirmed by the sniff; consume it from the buffer and
		// emit it unmodified.
		_, _ = j.br.Discard(2)
		j.out.Write([]byte{0xFF, 0xD8})
		j.started = true
		return nil
	}
	m, err := j.nextMarker()
	if err != nil {
		return err
	}
	switch {
	case m == 0x00:
		return fmt.Errorf("%w: stuffed byte outside scan data", ErrMalformed)
	case m == 0xD8: // nested SOI: structurally harmless, pass through
		j.out.Write([]byte{0xFF, 0xD8})
		return nil
	case m == 0xD9: // EOI: terminal; anything after it is dropped
		j.out.Write([]byte{0xFF, 0xD9})
		j.done = true
		return nil
	case m == 0xDA: // SOS: emit the segment header, then stream the scan
		payload, err := j.readSegment()
		if err != nil {
			return err
		}
		j.out.Write([]byte{0xFF, 0xDA})
		j.out.Write(binary.BigEndian.AppendUint16(nil, uint16(len(payload)+2)))
		j.out.Write(payload)
		j.raw = true
		return nil
	case m == 0x01 || (m >= 0xD0 && m <= 0xD7): // standalone markers
		j.out.Write([]byte{0xFF, m})
		return nil
	}
	payload, err := j.readSegment()
	if err != nil {
		return err
	}
	kept := j.filterSegment(m, payload)
	if kept == nil {
		return nil // dropped: loop continues at the next marker
	}
	j.out.Write([]byte{0xFF, m})
	j.out.Write(binary.BigEndian.AppendUint16(nil, uint16(len(kept)+2)))
	j.out.Write(kept)
	return nil
}

// nextMarker reads up to and including the marker code byte, mapping a
// premature end of the header area to ErrMalformed (fail closed).
func (j *jpegScrubber) nextMarker() (byte, error) {
	b, err := j.br.ReadByte()
	if err != nil {
		return 0, structuralErr(err, "JPEG headers")
	}
	if b != 0xFF {
		return 0, fmt.Errorf("%w: expected marker prefix, got 0x%02x", ErrMalformed, b)
	}
	for {
		m, err := j.br.ReadByte()
		if err != nil {
			return 0, structuralErr(err, "JPEG headers")
		}
		if m != 0xFF { // FF FF … fill bytes are skipped
			return m, nil
		}
	}
}

// readSegment reads a length-bearing segment (JPEG segment lengths cap at
// 64 KiB, so buffering per segment is bounded by construction).
func (j *jpegScrubber) readSegment() ([]byte, error) {
	var lb [2]byte
	if _, err := io.ReadFull(j.br, lb[:]); err != nil {
		return nil, structuralErr(err, "JPEG segment length")
	}
	n := binary.BigEndian.Uint16(lb[:])
	if n < 2 {
		return nil, fmt.Errorf("%w: JPEG segment length %d", ErrMalformed, n)
	}
	p := make([]byte, n-2)
	if _, err := io.ReadFull(j.br, p); err != nil {
		return nil, structuralErr(err, "JPEG segment payload")
	}
	return p, nil
}

// filterSegment applies the allow-list. nil means "drop".
func (j *jpegScrubber) filterSegment(m byte, payload []byte) []byte {
	switch {
	case m == 0xE0: // APP0: keep only JFIF (no user data; aids decoding)
		if bytes.HasPrefix(payload, []byte("JFIF\x00")) {
			return payload
		}
		return nil
	case m == 0xE2: // APP2: keep only the ICC profile (color fidelity)
		if bytes.HasPrefix(payload, []byte("ICC_PROFILE\x00")) {
			return payload
		}
		return nil
	case m == 0xE1: // APP1: rebuild Exif down to Orientation, drop XMP
		if !bytes.HasPrefix(payload, []byte("Exif\x00\x00")) {
			return nil
		}
		return orientationAPP1(payload)
	case m == 0xFE: // comment: dropped
		return nil
	case m >= 0xE3 && m <= 0xEF: // other APPn (IPTC lives in APP13): dropped
		return nil
	}
	// Structural markers (SOF/DQT/DHT/DRI/DAC/JPG ranges) survive verbatim;
	// anything else reserved or unknown is dropped — unknown never means kept.
	if (m >= 0xC0 && m <= 0xCF) || m == 0xDB || m == 0xDD {
		return payload
	}
	return nil
}

// orientationAPP1 rebuilds a minimal Exif APP1 containing only the
// Orientation tag, so scrubbed photos still rotate correctly while GPS,
// camera make, timestamps and the rest of IFD0 die. A corrupt Exif payload
// yields nil: the segment is dropped whole, which is privacy-safe.
func orientationAPP1(exifPayload []byte) []byte {
	tiff := exifPayload[6:] // after "Exif\x00\x00"
	if len(tiff) < 8 {
		return nil
	}
	le := bytes.Equal(tiff[:2], []byte("II"))
	be := bytes.Equal(tiff[:2], []byte("MM"))
	if !le && !be {
		return nil
	}
	u16 := func(b []byte) uint16 {
		if le {
			return binary.LittleEndian.Uint16(b)
		}
		return binary.BigEndian.Uint16(b)
	}
	u32 := func(b []byte) uint32 {
		if le {
			return binary.LittleEndian.Uint32(b)
		}
		return binary.BigEndian.Uint32(b)
	}
	if u16(tiff[2:4]) != 42 {
		return nil
	}
	off := int(u32(tiff[4:8]))
	if off < 8 || off+2 > len(tiff) {
		return nil
	}
	count := int(u16(tiff[off : off+2]))
	if off+2+count*12+4 > len(tiff) {
		return nil // entry table runs past the payload: corrupt
	}
	var orient uint16
	found := false
	for i := 0; i < count; i++ {
		e := tiff[off+2+i*12:]
		if u16(e[0:2]) != 0x0112 {
			continue
		}
		typ, n := u16(e[2:4]), u32(e[4:8])
		if n != 1 {
			continue
		}
		switch typ {
		case 3: // SHORT
			orient, found = u16(e[8:10]), true
		case 4: // LONG: some writers use it
			v := u32(e[8:12])
			if v <= 0xFFFF {
				orient, found = uint16(v), true
			}
		}
	}
	if !found || orient < 1 || orient > 8 {
		return nil
	}
	// Minimal little-endian TIFF: header, one-entry IFD0, no next IFD.
	t := []byte{'I', 'I'}
	t = binary.LittleEndian.AppendUint16(t, 42)
	t = binary.LittleEndian.AppendUint32(t, 8)
	t = binary.LittleEndian.AppendUint16(t, 1)
	t = binary.LittleEndian.AppendUint16(t, 0x0112)
	t = binary.LittleEndian.AppendUint16(t, 3)
	t = binary.LittleEndian.AppendUint32(t, 1)
	t = binary.LittleEndian.AppendUint16(t, orient)
	t = binary.LittleEndian.AppendUint16(t, 0)
	t = binary.LittleEndian.AppendUint32(t, 0)
	return append([]byte("Exif\x00\x00"), t...)
}

// ---- PNG ------------------------------------------------------------------

// pngScrubber walks PNG chunks: allow-listed chunks are copied byte-for-byte
// (lengths and CRCs stay valid — we never modify what we keep), everything
// else is discarded. The walk is terminal at IEND; trailing bytes after it
// are dropped.
type pngScrubber struct {
	br      *bufio.Reader
	out     bytes.Buffer
	pending int64 // bytes of the current kept chunk still to emit (data+crc)
	started bool
	done    bool
}

func (p *pngScrubber) Read(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	for {
		if p.out.Len() > 0 {
			return p.out.Read(b)
		}
		if p.pending > 0 {
			n := int64(len(b))
			if n > p.pending {
				n = p.pending
			}
			rn, err := p.br.Read(b[:n])
			p.pending -= int64(rn)
			if err != nil && p.pending > 0 {
				return rn, structuralErr(err, "PNG chunk data")
			}
			if rn > 0 || err != nil {
				return rn, err
			}
			continue
		}
		if p.done {
			return 0, io.EOF
		}
		if err := p.advance(); err != nil {
			return 0, err
		}
	}
}

func (p *pngScrubber) advance() error {
	if !p.started {
		p.br.Discard(8)
		p.out.Write(pngSig)
		p.started = true
		return nil
	}
	var hdr [8]byte
	if _, err := io.ReadFull(p.br, hdr[:]); err != nil {
		return structuralErr(err, "PNG chunk header (missing IEND?)")
	}
	n := binary.BigEndian.Uint32(hdr[:4])
	if n >= 0x80000000 {
		return fmt.Errorf("%w: PNG chunk length %d", ErrMalformed, n)
	}
	typ := string(hdr[4:8])
	if typ == "IEND" {
		if n != 0 {
			return fmt.Errorf("%w: IEND declares %d bytes", ErrMalformed, n)
		}
		var crc [4]byte
		if _, err := io.ReadFull(p.br, crc[:]); err != nil {
			return structuralErr(err, "PNG IEND")
		}
		p.out.Write(hdr[:])
		p.out.Write(crc[:])
		p.done = true
		return nil
	}
	if allowedPNGChunks[typ] {
		p.out.Write(hdr[:])
		p.pending = int64(n) + 4 // data + CRC (copied verbatim, never re-checked)
		return nil
	}
	// Dropped: discard data + CRC eagerly (bounded by the upload size cap).
	if _, err := io.CopyN(io.Discard, p.br, int64(n)+4); err != nil {
		return structuralErr(err, "PNG chunk")
	}
	return nil
}

// ---- WebP (RIFF) ----------------------------------------------------------

// riffScrubber walks RIFF chunks. RIFF has no terminator: a clean EOF at a
// chunk boundary is success, a mid-chunk end is ErrMalformed.
type riffScrubber struct {
	br      *bufio.Reader
	hdr     []byte // the sniffed 12-byte RIFF/WEBP header
	out     bytes.Buffer
	pending int64
	started bool
	done    bool
}

func (w *riffScrubber) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for {
		if w.out.Len() > 0 {
			return w.out.Read(p)
		}
		if w.pending > 0 {
			n := int64(len(p))
			if n > w.pending {
				n = w.pending
			}
			rn, err := w.br.Read(p[:n])
			w.pending -= int64(rn)
			if err != nil && w.pending > 0 {
				return rn, structuralErr(err, "WebP chunk")
			}
			if rn > 0 || err != nil {
				return rn, err
			}
			continue
		}
		if w.done {
			return 0, io.EOF
		}
		if err := w.advance(); err != nil {
			return 0, err
		}
	}
}

func (w *riffScrubber) advance() error {
	if !w.started {
		w.br.Discard(12)
		w.out.Write(w.hdr)
		w.started = true
		return nil
	}
	var hdr [8]byte
	if _, err := io.ReadFull(w.br, hdr[:]); err != nil {
		if errors.Is(err, io.EOF) { // clean boundary: RIFF ends, success
			w.done = true
			return nil
		}
		return structuralErr(err, "WebP chunk header")
	}
	size := int64(binary.LittleEndian.Uint32(hdr[4:8]))
	pad := size % 2
	if allowedWebPChunks[string(hdr[:4])] {
		w.out.Write(hdr[:])
		w.pending = size + pad
		return nil
	}
	if _, err := io.CopyN(io.Discard, w.br, size+pad); err != nil {
		return structuralErr(err, "WebP chunk")
	}
	return nil
}
