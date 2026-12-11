package linkpreview

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"workoverlord/internal/domain"
)

func TestDetectProviders(t *testing.T) {
	cases := []struct {
		url      string
		provider domain.LinkProvider
	}{
		{"https://www.youtube.com/watch?v=abc", domain.LinkProviderYouTube},
		{"https://youtu.be/abc", domain.LinkProviderYouTube},
		{"https://www.google.com/maps/@50.45,30.52,15z", domain.LinkProviderMaps},
		{"https://maps.app.goo.gl/abc", domain.LinkProviderMaps},
		{"https://www.openstreetmap.org/#map=15/50.45/30.52", domain.LinkProviderMaps},
		{"https://example.com/article", domain.LinkProviderGeneric},
	}
	for _, tc := range cases {
		got, _ := Detect(tc.url)
		if got != tc.provider {
			t.Fatalf("%s: got %s want %s", tc.url, got, tc.provider)
		}
	}
}

func TestDetectGeo(t *testing.T) {
	cases := []struct {
		url  string
		lat  float64
		lng  float64
		zoom int
	}{
		{"https://www.google.com/maps/@50.45,30.52,15z", 50.45, 30.52, 15},
		{"https://www.google.com/maps/place/Kyiv/@50.45,30.52,12z", 50.45, 30.52, 12},
		{"https://www.google.com/maps?q=50.45,30.52", 50.45, 30.52, 0},
		{"https://www.openstreetmap.org/#map=14/50.45/30.52", 50.45, 30.52, 14},
		{"https://www.openstreetmap.org/?mlat=50.45&mlon=30.52", 50.45, 30.52, 0},
	}
	for _, tc := range cases {
		_, geo := Detect(tc.url)
		if geo == nil || geo.Lat != tc.lat || geo.Lng != tc.lng || geo.Zoom != tc.zoom {
			t.Fatalf("%s: got %+v", tc.url, geo)
		}
	}
	if _, geo := Detect("https://www.google.com/maps/@100,200,5z"); geo != nil {
		t.Fatalf("out-of-range coordinates must be dropped: %+v", geo)
	}
}

func TestPreviewerExtractsOpenGraph(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/article", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<html><head>
			<title>Fallback title</title>
			<meta property="og:title" content="Portable &amp; nice" />
			<meta property="og:description" content="A description" />
			<meta property="og:site_name" content="Example" />
			<meta property="og:image" content="/preview.png" />
		</head></html>`))
	})
	mux.HandleFunc("/preview.png", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(tinyPNG)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	p := New(WithAllowPrivate(true))
	got, err := p.Preview(context.Background(), srv.URL+"/article")
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Portable & nice" || got.Description != "A description" ||
		got.SiteName != "Example" || got.Provider != domain.LinkProviderGeneric {
		t.Fatalf("metadata mismatch: %+v", got)
	}
	if string(got.Image) != string(tinyPNG) || got.ImageMIME != "image/png" {
		t.Fatalf("image mismatch: mime=%q len=%d", got.ImageMIME, len(got.Image))
	}
}

func TestPreviewerRefusesPrivateTargetsByDefault(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<title>secret</title>"))
	}))
	defer srv.Close()

	p := New()
	if _, err := p.Preview(context.Background(), srv.URL); err == nil {
		t.Fatal("loopback fetch must be refused without WithAllowPrivate")
	}
}

func TestMapsPreviewDoesNotFetchPage(t *testing.T) {
	p := New()
	got, err := p.Preview(context.Background(), "https://www.google.com/maps/@50.45,30.52,15z")
	if err != nil {
		t.Fatal(err)
	}
	if got.Provider != domain.LinkProviderMaps || got.Geo == nil || got.Geo.Zoom != 15 {
		t.Fatalf("map preview: %+v", got)
	}
	if got.Image != nil {
		t.Fatal("map previews must be rendered by the client, not fetched")
	}
}

func TestStubIsDeterministic(t *testing.T) {
	got, err := Stub{}.Preview(context.Background(), "https://youtu.be/abc")
	if err != nil {
		t.Fatal(err)
	}
	if got.Provider != domain.LinkProviderYouTube || !strings.Contains(got.Title, "youtu.be") {
		t.Fatalf("stub: %+v", got)
	}
	if len(got.Image) == 0 || got.ImageMIME != "image/png" {
		t.Fatalf("stub image: %+v", got.ImageMIME)
	}
}
