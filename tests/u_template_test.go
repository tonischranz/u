package main

import (
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandleIndexServesEmbeddedTemplate(t *testing.T) {
	rec := httptest.NewRecorder()
	handleIndex(rec, httptest.NewRequest("GET", "/", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	for _, want := range []string{
		"<!DOCTYPE html>",
		`<link rel="manifest" href="/manifest.webmanifest">`,
		`<tbody id="results"></tbody>`,
		`<dialog id="character-dialog"`,
		`<dialog id="age-dialog"`,
		`https://esm.run/age-encryption`,
		`/character/`,
	} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("response body does not contain %q", want)
		}
	}
}

func TestManifestAndIconAreServed(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /manifest.webmanifest", handleManifest)
	mux.HandleFunc("GET /icon.svg", handleIcon)

	manifestRec := httptest.NewRecorder()
	mux.ServeHTTP(manifestRec, httptest.NewRequest(http.MethodGet, "/manifest.webmanifest", nil))
	if manifestRec.Code != http.StatusOK {
		t.Fatalf("manifest status = %d, want %d", manifestRec.Code, http.StatusOK)
	}
	if got := manifestRec.Header().Get("Content-Type"); got != "application/manifest+json" {
		t.Errorf("manifest Content-Type = %q, want application/manifest+json", got)
	}
	var manifestData struct {
		Name        string `json:"name"`
		Display     string `json:"display"`
		StartURL    string `json:"start_url"`
		Icon        []struct {
			Src string `json:"src"`
		} `json:"icons"`
	}
	if err := json.Unmarshal(manifestRec.Body.Bytes(), &manifestData); err != nil {
		t.Fatalf("manifest is not valid JSON: %v", err)
	}
	if manifestData.Name == "" || manifestData.Display != "standalone" || manifestData.StartURL != "/" {
		t.Errorf("manifest has unexpected app settings: %+v", manifestData)
	}
	if len(manifestData.Icon) != 1 || manifestData.Icon[0].Src != "/icon.svg" {
		t.Errorf("manifest icons = %+v, want /icon.svg", manifestData.Icon)
	}

	iconRec := httptest.NewRecorder()
	mux.ServeHTTP(iconRec, httptest.NewRequest(http.MethodGet, "/icon.svg", nil))
	if iconRec.Code != http.StatusOK {
		t.Fatalf("icon status = %d, want %d", iconRec.Code, http.StatusOK)
	}
	if got := iconRec.Header().Get("Content-Type"); got != "image/svg+xml" {
		t.Errorf("icon Content-Type = %q, want image/svg+xml", got)
	}
	if !strings.Contains(iconRec.Body.String(), "<svg") {
		t.Error("icon response is not SVG")
	}
}

func TestHandleCharacterServesUnicodeDetails(t *testing.T) {
	originalCharacters := characters
	characters = []UnicodeChar{{
		CodePoint: "U+2603",
		Char:      "☃",
		Name:      "SNOWMAN",
		Category:  "So",
		Annotations: []characterAnnotation{
			{Language: "en", Terms: "snowman"},
			{Language: "de", Terms: "Schneemann"},
			{Language: "fr", Terms: "bonhomme de neige"},
		},
		CombiningClass: "0",
		BidiClass:      "ON",
	}}
	defer func() { characters = originalCharacters }()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /character/{codePoint}", handleCharacter)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/character/2603", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	for _, want := range []string{
		"SNOWMAN",
		"2603",
		"Canonical combining class",
		"Bidirectional class",
		"en",
		"snowman",
		"de",
		"Schneemann",
		"fr",
		"bonhomme de neige",
	} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("detail page does not contain %q", want)
		}
	}
}

func TestHandleCharacterServesFlagSequences(t *testing.T) {
	originalCharacters := characters
	characters = []UnicodeChar{
		{CodePoint: "U+1F1FA", Char: "🇺", Name: "REGIONAL INDICATOR SYMBOL LETTER U", Category: "So"},
		{CodePoint: "U+1F1F8", Char: "🇸", Name: "REGIONAL INDICATOR SYMBOL LETTER S", Category: "So"},
	}
	defer func() { characters = originalCharacters }()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /character/{codePoint}", handleCharacter)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/character/1F1FA%20U%2B1F1F8", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := html.UnescapeString(rec.Body.String())
	for _, want := range []string{
		"🇺🇸",
		"FLAG: US (United States)",
		"U+1F1FA U+1F1F8",
		"Sequence components",
		"REGIONAL INDICATOR SYMBOL LETTER U",
		"REGIONAL INDICATOR SYMBOL LETTER S",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("sequence detail page does not contain %q", want)
		}
	}
}

func TestFlagCountryName(t *testing.T) {
	for _, test := range []struct {
		region string
		want   string
	}{
		{region: "US", want: "United States"},
		{region: "GB", want: "United Kingdom"},
		{region: "ZZ", want: ""},
	} {
		t.Run(test.region, func(t *testing.T) {
			if got := flagCountryName(test.region); got != test.want {
				t.Errorf("flagCountryName(%q) = %q, want %q", test.region, got, test.want)
			}
		})
	}
}

func TestHandleCharacterRejectsInvalidAndUnknownCodePoints(t *testing.T) {
	originalCharacters := characters
	characters = []UnicodeChar{{CodePoint: "U+2603", Name: "SNOWMAN"}}
	defer func() { characters = originalCharacters }()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /character/{codePoint}", handleCharacter)
	for _, test := range []struct {
		path       string
		wantStatus int
	}{
		{path: "/character/not-hex", wantStatus: http.StatusBadRequest},
		{path: "/character/2604", wantStatus: http.StatusNotFound},
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, test.path, nil))
		if rec.Code != test.wantStatus {
			t.Errorf("%s status = %d, want %d", test.path, rec.Code, test.wantStatus)
		}
	}
}
