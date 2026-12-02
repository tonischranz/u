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
	for _, want := range []string{"<!DOCTYPE html>", `<tbody id="results"></tbody>`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("response body does not contain %q", want)
		}
	}
}
