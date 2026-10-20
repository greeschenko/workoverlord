package media

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"strings"
	"testing"
)

// ---- fixtures -------------------------------------------------------------

// rgbImage is a small decodable source image for the stdlib encoders.
func rgbImage(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 40), G: uint8(y * 40), B: 90, A: 255})
		}
	}
	return img
}

// jpegBytes encodes img with the stdlib encoder — a real, decodable JPEG
// starting with SOI.
func jpegBytes(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatalf("encode jpeg fixture: %v", err)
	}
	return buf.Bytes()
}

// exifSegment builds a camera-like APP1 segment: little-endian TIFF with
// IFD0 entries Orientation, GPS-pointer and Make, plus a GPS IFD. This is
// exactly the privacy leak stage 8 exists to close.
func exifSegment(t *testing.T, orientation uint16) []byte {
	t.Helper()
	// Layout from TIFF start (offsets below are relative to it):
	//   0..8    header "II", 42, IFD0 offset 8
	//   8..50   IFD0: count(2) + 3 entries(36) + next(4)
	//   50..58  "TestCam\0"  (Make value)
	//   58..76  GPS IFD: count(2) + 1 entry(12) + next(4)
	var tiff bytes.Buffer
	tiff.WriteString("II")
	tiff.Write(binary.LittleEndian.AppendUint16(nil, 42))
	tiff.Write(binary.LittleEndian.AppendUint32(nil, 8))
	tiff.Write(binary.LittleEndian.AppendUint16(nil, 3)) // entry count
	// Orientation (SHORT, inline value).
	tiff.Write(binary.LittleEndian.AppendUint16(nil, 0x0112))
	tiff.Write(binary.LittleEndian.AppendUint16(nil, 3))
	tiff.Write(binary.LittleEndian.AppendUint32(nil, 1))
	tiff.Write(binary.LittleEndian.AppendUint16(nil, orientation))
	tiff.Write(binary.LittleEndian.AppendUint16(nil, 0))
	// GPS pointer (LONG, offset to the GPS IFD at 58).
	tiff.Write(binary.LittleEndian.AppendUint16(nil, 0x8825))
	tiff.Write(binary.LittleEndian.AppendUint16(nil, 4))
	tiff.Write(binary.LittleEndian.AppendUint32(nil, 1))
	tiff.Write(binary.LittleEndian.AppendUint32(nil, 58))
	// Make (ASCII, offset to "TestCam\0" at 50).
	tiff.Write(binary.LittleEndian.AppendUint16(nil, 0x010F))
	tiff.Write(binary.LittleEndian.AppendUint16(nil, 2))
	tiff.Write(binary.LittleEndian.AppendUint32(nil, 8))
	tiff.Write(binary.LittleEndian.AppendUint32(nil, 50))
	tiff.Write(binary.LittleEndian.AppendUint32(nil, 0)) // no next IFD
	tiff.WriteString("TestCam\x00")
	// GPS IFD: one GPSLatitudeRef entry.
	tiff.Write(binary.LittleEndian.AppendUint16(nil, 1))
	tiff.Write(binary.LittleEndian.AppendUint16(nil, 0x0001))
	tiff.Write(binary.LittleEndian.AppendUint16(nil, 2))
	tiff.Write(binary.LittleEndian.AppendUint32(nil, 4))
	tiff.WriteString("N\x00\x00\x00")
	tiff.Write(binary.LittleEndian.AppendUint32(nil, 0))

	payload := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	return appSegment(0xE1, payload)
}

// appSegment builds an APPn-style marker segment: FF En, big-endian length
// (including the two length bytes), payload.
func appSegment(marker byte, payload []byte) []byte {
	out := []byte{0xFF, marker}
	out = binary.BigEndian.AppendUint16(out, uint16(len(payload)+2))
	return append(out, payload...)
}

// cameraJPEG = stdlib JPEG with metadata segments injected after SOI —
// GPS EXIF, XMP, IPTC comment, a plain comment, an unknown APPn, and a
// legitimate JFIF APP0 that must survive.
func cameraJPEG(t *testing.T) []byte {
	t.Helper()
	enc := jpegBytes(t, rgbImage(4, 4))
	in := append([]byte{}, enc[:2]...) // SOI
	in = append(in, exifSegment(t, 6)...)
	in = append(in, appSegment(0xE1, append([]byte("http://ns.adobe.com/xap/1.0/\x00"),
		[]byte("<x>SECRET-XMP-MARKER</x>")...))...)
	in = append(in, appSegment(0xFE, []byte("SECRET-COM-MARKER"))...)
	in = append(in, appSegment(0xED, append([]byte("Photoshop 3.0\x00"),
		[]byte("SECRET-IPTC")...))...)
	in = append(in, appSegment(0xE5, []byte("SECRET-APP5"))...)
	in = append(in, appSegment(0xE0, append([]byte("JFIF\x00"), 0x01, 0x02, 0x00, 0x00, 0x01, 0x00, 0x01, 0x00, 0x00))...)
	return append(in, enc[2:]...)
}

// pngChunk builds a PNG chunk: big-endian length, type, data, IEEE CRC of
// type+data.
func pngChunk(typ string, data []byte) []byte {
	var out bytes.Buffer
	out.Write(binary.BigEndian.AppendUint32(nil, uint32(len(data))))
	out.WriteString(typ)
	out.Write(data)
	crc := crc32.NewIEEE()
	crc.Write([]byte(typ))
	crc.Write(data)
	out.Write(binary.BigEndian.AppendUint32(nil, crc.Sum32()))
	return out.Bytes()
}

// splitPNG returns the chunk list (type + data) of a stdlib PNG.
func splitPNG(t *testing.T, b []byte) []chunk {
	t.Helper()
	var out []chunk
	p := b[len(pngSig):]
	for len(p) > 0 {
		if len(p) < 12 {
			t.Fatalf("fixture png truncated: %d bytes left", len(p))
		}
		n := binary.BigEndian.Uint32(p[:4])
		typ := string(p[4:8])
		if uint32(len(p)) < 12+n {
			t.Fatalf("fixture png chunk %q overruns", typ)
		}
		out = append(out, chunk{typ, append([]byte{}, p[8:8+n]...)})
		if typ == "IEND" {
			break
		}
		p = p[12+n:]
	}
	return out
}

type chunk struct {
	typ  string
	data []byte
}

// cameraPNG = stdlib PNG with private chunks injected before IDAT: tEXt,
// eXIf and tIME — all must be stripped; rendering chunks must survive.
func cameraPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, rgbImage(4, 4)); err != nil {
		t.Fatalf("encode png fixture: %v", err)
	}
	out := append([]byte{}, pngSig...)
	for _, c := range splitPNG(t, buf.Bytes()) {
		switch c.typ {
		case "IDAT":
			out = append(out, pngChunk("tEXt", []byte("Comment\x00SECRET-PNG-TEXT"))...)
			out = append(out, pngChunk("eXIf", []byte("SECRET-PNG-EXIF"))...)
			out = append(out, pngChunk("tIME", []byte{0x07, 0xE8, 0x01, 0x01, 0x00, 0x00, 0x00})...)
			out = append(out, pngChunk(c.typ, c.data)...)
		default:
			out = append(out, pngChunk(c.typ, c.data)...)
		}
	}
	return out
}

// riffChunk builds a WebP/RIFF chunk with correct (odd-size) padding.
func riffChunk(id string, data []byte) []byte {
	out := append([]byte{}, id...)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(data)))
	out = append(out, data...)
	if len(data)%2 == 1 {
		out = append(out, 0x00)
	}
	return out
}

// cameraWebP builds RIFF/WEBP containing real-format chunks plus EXIF and
// XMP chunks that must be stripped.
func cameraWebP() []byte {
	var body bytes.Buffer
	body.WriteString("WEBP")
	body.Write(riffChunk("VP8 ", []byte{0x9D, 0x01, 0x2A, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}))
	body.Write(riffChunk("EXIF", []byte("SECRET-WEBP-EXIF"))) // 17 bytes, odd → padding
	body.Write(riffChunk("VP8L", []byte{0x2F, 0x00, 0x00, 0x00, 0x10}))
	body.Write(riffChunk("XMP ", []byte("<x>SECRET-WEBP-XMP</x>")))
	out := append([]byte{}, "RIFF"...)
	out = binary.LittleEndian.AppendUint32(out, uint32(body.Len()))
	return append(out, body.Bytes()...)
}

// ---- helpers --------------------------------------------------------------

// readAll drains r and wraps structural failures so the test reads
// errors.Is(err, ErrMalformed).
func readAll(t *testing.T, r io.Reader) ([]byte, error) {
	t.Helper()
	b, err := io.ReadAll(r)
	return b, err
}

// jpegWalk is an independent marker walker for assertions: it returns every
// segment before SOS as (marker, payload) pairs.
func jpegWalk(t *testing.T, b []byte) []struct {
	marker  byte
	payload []byte
} {
	t.Helper()
	if len(b) < 2 || b[0] != 0xFF || b[1] != 0xD8 {
		t.Fatalf("output does not start with SOI: % x", b[:min(len(b), 4)])
	}
	var segs []struct {
		marker  byte
		payload []byte
	}
	p := b[2:]
	for {
		if len(p) < 2 || p[0] != 0xFF {
			t.Fatalf("broken marker walk at % x", p[:min(len(p), 4)])
		}
		m := p[1]
		p = p[2:]
		switch {
		case m == 0xDA: // SOS: header then entropy data
			n := int(binary.BigEndian.Uint16(p[:2]))
			segs = append(segs, struct {
				marker  byte
				payload []byte
			}{m, append([]byte{}, p[2:n]...)})
			return segs
		case m == 0xD9 || (m >= 0xD0 && m <= 0xD7) || m == 0x01:
			segs = append(segs, struct {
				marker  byte
				payload []byte
			}{m, nil})
			if m == 0xD9 {
				return segs
			}
		default:
			n := int(binary.BigEndian.Uint16(p[:2]))
			if n < 2 || len(p) < n {
				t.Fatalf("segment %02x truncated", m)
			}
			segs = append(segs, struct {
				marker  byte
				payload []byte
			}{m, append([]byte{}, p[2:n]...)})
			p = p[n:]
		}
	}
}

// ifd0Tags parses the TIFF header of an Exif payload and returns the IFD0
// entries as tag → value. Test-side parsing, deliberately separate from the
// production implementation.
func ifd0Tags(t *testing.T, payload []byte) map[uint16]uint32 {
	t.Helper()
	if len(payload) < 6 || string(payload[:6]) != "Exif\x00\x00" {
		t.Fatalf("APP1 payload is not Exif: %q", payload[:min(len(payload), 8)])
	}
	tiff := payload[6:]
	le := string(tiff[:2]) == "II"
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
		t.Fatalf("bad TIFF magic %d", u16(tiff[2:4]))
	}
	off := int(u32(tiff[4:8]))
	count := int(u16(tiff[off : off+2]))
	tags := map[uint16]uint32{}
	for i := 0; i < count; i++ {
		e := tiff[off+2+i*12:]
		tags[u16(e[0:2])] = u32(e[8:12])
	}
	return tags
}

func containsAll(t *testing.T, hay []byte, needles ...string) {
	t.Helper()
	for _, n := range needles {
		if bytes.Contains(hay, []byte(n)) {
			t.Errorf("output still contains %q", n)
		}
	}
}

// ---- tests ----------------------------------------------------------------

func TestScrubJPEG(t *testing.T) {
	in := cameraJPEG(t)
	out, scrubbed := Scrub(bytes.NewReader(in))
	if !scrubbed {
		t.Fatal("expected jpeg to be scrubbed")
	}
	b, err := readAll(t, out)
	if err != nil {
		t.Fatalf("read scrubbed jpeg: %v", err)
	}
	if _, _, err := image.DecodeConfig(bytes.NewReader(b)); err != nil {
		t.Fatalf("scrubbed jpeg no longer decodes: %v", err)
	}
	containsAll(t, b, "SECRET-XMP-MARKER", "SECRET-COM-MARKER", "SECRET-IPTC", "SECRET-APP5", "TestCam")

	// Exactly one APP1 survives: Exif with Orientation only.
	var app1 [][]byte
	var hasJFIF bool
	for _, s := range jpegWalk(t, b) {
		if s.marker == 0xE1 {
			app1 = append(app1, s.payload)
		}
		if s.marker == 0xE0 && bytes.HasPrefix(s.payload, []byte("JFIF\x00")) {
			hasJFIF = true
		}
	}
	if len(app1) != 1 {
		t.Fatalf("expected exactly one APP1, got %d", len(app1))
	}
	tags := ifd0Tags(t, app1[0])
	if len(tags) != 1 {
		t.Fatalf("expected only Orientation in rebuilt Exif, got tags %v", tags)
	}
	if v, ok := tags[0x0112]; !ok || v != 6 {
		t.Fatalf("orientation not preserved: ok=%v value=%d", ok, v)
	}
	if _, ok := tags[0x8825]; ok {
		t.Fatal("GPS pointer survived the scrub")
	}
	if !hasJFIF {
		t.Fatal("JFIF APP0 should be kept (harmless, aids decoding)")
	}
}

func TestScrubJPEGMalformedExifDropsSegment(t *testing.T) {
	// Structurally sound JPEG; only the Exif payload is corrupt. The segment
	// must be dropped wholesale (privacy-safe) without failing the upload.
	enc := jpegBytes(t, rgbImage(4, 4))
	in := append([]byte{}, enc[:2]...)
	in = append(in, appSegment(0xE1, []byte("Exif\x00\x00NOT-A-TIFF-AT-ALL"))...)
	in = append(in, enc[2:]...)

	out, scrubbed := Scrub(bytes.NewReader(in))
	if !scrubbed {
		t.Fatal("expected jpeg to be scrubbed")
	}
	b, err := readAll(t, out)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if _, _, err := image.DecodeConfig(bytes.NewReader(b)); err != nil {
		t.Fatalf("output does not decode: %v", err)
	}
	for _, s := range jpegWalk(t, b) {
		if s.marker == 0xE1 {
			t.Fatal("corrupt Exif APP1 should be dropped entirely")
		}
	}
}

func TestScrubJPEGTruncatedRejected(t *testing.T) {
	full := jpegBytes(t, rgbImage(2, 2))
	sos := bytes.Index(full, []byte{0xFF, 0xDA})
	if sos < 0 {
		t.Fatal("fixture has no SOS")
	}
	cases := map[string][]byte{
		"eof mid-APP1":   {0xFF, 0xD8, 0xFF, 0xE1, 0x00, 0x20, 'E', 'x', 'i', 'f'},
		"eof at marker":  full[:sos], // cut exactly where the SOS marker starts
		"bad length":     {0xFF, 0xD8, 0xFF, 0xE1, 0x00, 0x01, 0x00},
		"garbage marker": {0xFF, 0xD8, 0xFF, 0x12, 0x34, 0xFF, 0xD9},
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			out, scrubbed := Scrub(bytes.NewReader(in))
			if !scrubbed {
				t.Fatal("expected sniffed jpeg")
			}
			if _, err := readAll(t, out); !errors.Is(err, ErrMalformed) {
				t.Fatalf("expected ErrMalformed, got %v", err)
			}
		})
	}
}

func TestScrubJPEGTruncatedScanAccepted(t *testing.T) {
	// Headers complete (SOS reached) but the entropy scan is cut: all
	// metadata decisions were already made, so the output is accepted and
	// simply ends where the input did.
	full := jpegBytes(t, rgbImage(8, 8))
	sos := bytes.Index(full, []byte{0xFF, 0xDA})
	if sos < 0 {
		t.Fatal("fixture has no SOS")
	}
	in := full[:sos+20] // SOS marker + header start, scan cut short

	out, _ := Scrub(bytes.NewReader(in))
	b, err := readAll(t, out)
	if err != nil {
		t.Fatalf("truncated scan should be accepted, got %v", err)
	}
	if !bytes.HasPrefix(b, []byte{0xFF, 0xD8}) {
		t.Fatal("output must start with SOI")
	}
	if len(b) > len(in) {
		t.Fatal("output larger than input")
	}
}

func TestScrubPNG(t *testing.T) {
	in := cameraPNG(t)
	out, scrubbed := Scrub(bytes.NewReader(in))
	if !scrubbed {
		t.Fatal("expected png to be scrubbed")
	}
	b, err := readAll(t, out)
	if err != nil {
		t.Fatalf("read scrubbed png: %v", err)
	}
	if _, err := png.DecodeConfig(bytes.NewReader(b)); err != nil {
		t.Fatalf("scrubbed png no longer decodes: %v", err)
	}
	containsAll(t, b, "SECRET-PNG-TEXT", "SECRET-PNG-EXIF")

	for _, c := range splitPNG(t, b) {
		if !allowedPNGChunks[c.typ] {
			t.Errorf("disallowed chunk %q survived", c.typ)
		}
	}
}

func TestScrubPNGTruncatedRejected(t *testing.T) {
	full := cameraPNG(t)
	// Cut before IEND: structurally incomplete PNG must fail closed.
	in := full[:len(full)-12]
	out, scrubbed := Scrub(bytes.NewReader(in))
	if !scrubbed {
		t.Fatal("expected sniffed png")
	}
	if _, err := readAll(t, out); !errors.Is(err, ErrMalformed) {
		t.Fatalf("expected ErrMalformed, got %v", err)
	}
}

func TestScrubWebP(t *testing.T) {
	in := cameraWebP()
	out, scrubbed := Scrub(bytes.NewReader(in))
	if !scrubbed {
		t.Fatal("expected webp to be scrubbed")
	}
	b, err := readAll(t, out)
	if err != nil {
		t.Fatalf("read scrubbed webp: %v", err)
	}
	containsAll(t, b, "SECRET-WEBP-EXIF", "SECRET-WEBP-XMP")
	if !bytes.Equal(b[:4], []byte("RIFF")) || !bytes.Equal(b[8:12], []byte("WEBP")) {
		t.Fatal("RIFF/WEBP header damaged")
	}
	// Structural walk: only allow-listed chunk ids, padding respected.
	p := b[12:]
	seen := map[string]bool{}
	for len(p) > 0 {
		if len(p) < 8 {
			t.Fatalf("dangling %d bytes at chunk boundary", len(p))
		}
		id := string(p[:4])
		n := int(binary.LittleEndian.Uint32(p[4:8]))
		if !allowedWebPChunks[id] {
			t.Errorf("disallowed chunk %q survived", id)
		}
		seen[id] = true
		pad := n % 2
		if len(p) < 8+n+pad {
			t.Fatalf("chunk %q overruns", id)
		}
		p = p[8+n+pad:]
	}
	if !seen["VP8 "] || !seen["VP8L"] {
		t.Fatalf("image chunks lost: %v", seen)
	}
}

func TestScrubWebPTruncatedRejected(t *testing.T) {
	in := cameraWebP()
	// Cut the last chunk two bytes into its declared data: the length can no
	// longer be trusted, so the walk fails closed.
	xmp := bytes.LastIndex(in, []byte("XMP "))
	if xmp < 0 {
		t.Fatal("fixture has no XMP chunk")
	}
	out, scrubbed := Scrub(bytes.NewReader(in[:xmp+8+2]))
	if !scrubbed {
		t.Fatal("expected sniffed webp")
	}
	if _, err := io.ReadAll(out); !errors.Is(err, ErrMalformed) {
		t.Fatalf("expected ErrMalformed, got %v", err)
	}
}

func TestScrubPassthrough(t *testing.T) {
	cases := map[string][]byte{
		"text":         []byte("just some notes, no media"),
		"mp4":          append([]byte{0x00, 0x00, 0x00, 0x20, 'f', 't', 'y', 'p'}, make([]byte, 32)...),
		"riff avi":     []byte("RIFF\x24\x00\x00\x00AVI LIST"),
		"gif":          []byte("GIF89a" + strings.Repeat("\x00", 10)),
		"tiny":         {0xFF},
		"jpeg magic 3": {0xFF, 0xD8, 0xFF},
		"empty":        {},
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			out, scrubbed := Scrub(bytes.NewReader(in))
			if scrubbed {
				// A bare JPEG magic with no structure is recognized — that one
				// must be rejected, not passed through.
				if _, err := io.ReadAll(out); !errors.Is(err, ErrMalformed) {
					t.Fatalf("recognized but unusable content: expected ErrMalformed, got %v", err)
				}
				return
			}
			b, err := io.ReadAll(out)
			if err != nil {
				t.Fatalf("passthrough read: %v", err)
			}
			if !bytes.Equal(b, in) {
				t.Fatalf("passthrough changed content: %q != %q", b, in)
			}
		})
	}
}
