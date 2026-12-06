package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCORSMiddleware(t *testing.T) {
	nextCalled := false
	handler := corsMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
		w.WriteHeader(http.StatusOK)
	}))

	tests := []struct {
		name                string
		method              string
		origin              string
		wantStatus           int
		wantAllowOrigin      string
		wantAllowMethods     string
		wantNextHandlerCall  bool
	}{
		{
			name:               "allowed origin",
			method:             http.MethodGet,
			origin:             "https://tsd.life",
			wantStatus:          http.StatusOK,
			wantAllowOrigin:     "https://tsd.life",
			wantNextHandlerCall: true,
		},
		{
			name:               "disallowed origin",
			method:             http.MethodGet,
			origin:             "https://evil.example",
			wantStatus:          http.StatusOK,
			wantNextHandlerCall: true,
		},
		{
			name:               "allowed preflight",
			method:             http.MethodOptions,
			origin:             "http://localhost:5173",
			wantStatus:          http.StatusNoContent,
			wantAllowOrigin:     "http://localhost:5173",
			wantAllowMethods:    "GET, OPTIONS",
			wantNextHandlerCall: false,
		},
		{
			name:               "disallowed preflight",
			method:             http.MethodOptions,
			origin:             "https://evil.example",
			wantStatus:          http.StatusForbidden,
			wantNextHandlerCall: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			nextCalled = false
			req := httptest.NewRequest(tt.method, "/", nil)
			req.Header.Set("Origin", tt.origin)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != tt.wantAllowOrigin {
				t.Errorf("Access-Control-Allow-Origin = %q, want %q", got, tt.wantAllowOrigin)
			}
			if got := rec.Header().Get("Access-Control-Allow-Methods"); got != tt.wantAllowMethods {
				t.Errorf("Access-Control-Allow-Methods = %q, want %q", got, tt.wantAllowMethods)
			}
			if nextCalled != tt.wantNextHandlerCall {
				t.Errorf("next handler called = %t, want %t", nextCalled, tt.wantNextHandlerCall)
			}
		})
	}
}

func TestParseUnicodeAnnotations(t *testing.T) {
	path := filepath.Join(t.TempDir(), "annotations.xml")
	data := `<ldml><annotations>
		<annotation cp="☃">neige | snow</annotation>
		<annotation cp="☃" type="tts">bonhomme de neige</annotation>
		<annotation cp="☃️">emoji avec variation selector</annotation>
	</annotations></ldml>`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}

	annotations, err := parseUnicodeAnnotations(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.TrimSpace(annotations["☃"]), "neige | snow bonhomme de neige"; got != want {
		t.Errorf("annotation terms = %q, want %q", got, want)
	}
	if _, ok := annotations["☃️"]; ok {
		t.Error("multi-codepoint annotation should not be indexed as a single character")
	}
}

func TestParseUnicodeDataIncludesCharacterProperties(t *testing.T) {
	path := filepath.Join(t.TempDir(), "UnicodeData.txt")
	data := "2603;SNOWMAN;So;0;ON;;;;;N;;;;;\n"
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}

	characters, err := parseUnicodeData(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(characters) != 1 {
		t.Fatalf("parsed %d characters, want 1", len(characters))
	}
	character := characters[0]
	if character.CombiningClass != "0" || character.BidiClass != "ON" || character.BidiMirrored != "N" {
		t.Errorf("parsed properties = (%q, %q, %q), want (%q, %q, %q)",
			character.CombiningClass, character.BidiClass, character.BidiMirrored, "0", "ON", "N")
	}
}

func TestApplyCharacterAnnotationsPreservesEachLanguage(t *testing.T) {
	characters := []UnicodeChar{{Char: "☃"}}
	annotations := map[string]map[string]string{
		"en": {"☃": " snowman"},
		"de": {"☃": " Schneemann"},
		"fr": {"☃": " bonhomme de neige"},
	}

	applyCharacterAnnotations(characters, annotations)

	if got, want := len(characters[0].Annotations), len(searchLanguages); got != want {
		t.Fatalf("got %d language annotations, want %d", got, want)
	}
	for i, language := range searchLanguages {
		if got := characters[0].Annotations[i].Language; got != language {
			t.Errorf("annotation %d language = %q, want %q", i, got, language)
		}
	}
	if got, want := characters[0].searchText, "  SNOWMAN  SCHNEEMANN  BONHOMME DE NEIGE"; got != want {
		t.Errorf("search text = %q, want %q", got, want)
	}
}

func TestHandleSearchMatchesLocalizedAnnotations(t *testing.T) {
	originalCharacters := characters
	characters = []UnicodeChar{{
		CodePoint:  "U+2603",
		Char:       "☃",
		Name:       "SNOWMAN",
		Category:   "So",
		searchText: "SCHNEEMANN BONHOMME DE NEIGE",
	}}
	defer func() { characters = originalCharacters }()

	for _, query := range []string{"SCHNEEMANN", "BONHOMME DE NEIGE"} {
		rec := httptest.NewRecorder()
		handleSearch(rec, httptest.NewRequest(http.MethodGet, "/search?q="+strings.ReplaceAll(query, " ", "+"), nil))
		if rec.Code != http.StatusOK {
			t.Errorf("query %q returned status %d, want %d", query, rec.Code, http.StatusOK)
		}
		if !strings.Contains(rec.Body.String(), `"codePoint":"U+2603"`) {
			t.Errorf("query %q did not find the annotated character: %s", query, rec.Body.String())
		}
	}
}

func TestHandleSearchMatchesCharacter(t *testing.T) {
	originalCharacters := characters
	characters = []UnicodeChar{{
		CodePoint: "U+1F600",
		Char:      "😀",
		Name:      "GRINNING FACE",
		Category:  "So",
	}}
	defer func() { characters = originalCharacters }()

	rec := httptest.NewRecorder()
	handleSearch(rec, httptest.NewRequest(http.MethodGet, "/search?q=%F0%9F%98%80", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("returned status %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), `"codePoint":"U+1F600"`) {
		t.Errorf("did not find the pasted character: %s", rec.Body.String())
	}
}

func TestHandleSearchReturnsFlagForTwoLetters(t *testing.T) {
	for _, query := range []string{"US", "us"} {
		t.Run(query, func(t *testing.T) {
			rec := httptest.NewRecorder()
			handleSearch(rec, httptest.NewRequest(http.MethodGet, "/search?q="+query, nil))

			if rec.Code != http.StatusOK {
				t.Fatalf("returned status %d, want %d", rec.Code, http.StatusOK)
			}
			if !strings.Contains(rec.Body.String(), `"char":"🇺🇸"`) {
				t.Errorf("did not find the US flag result: %s", rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), `"name":"FLAG: US"`) {
				t.Errorf("did not find the flag name: %s", rec.Body.String())
			}
		})
	}
}

func TestHandleSearchDoesNotReturnFlagForMixedCase(t *testing.T) {
	rec := httptest.NewRecorder()
	handleSearch(rec, httptest.NewRequest(http.MethodGet, "/search?q=uS", nil))

	if strings.Contains(rec.Body.String(), `"name":"FLAG: US"`) {
		t.Errorf("returned a flag result for mixed-case query: %s", rec.Body.String())
	}
}
