package main

import (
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
		`<tbody id="results"></tbody>`,
		`<dialog id="character-dialog"`,
		`/character/`,
	} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("response body does not contain %q", want)
		}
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
