package main

import (
	"net/http"
	"net/http/httptest"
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
