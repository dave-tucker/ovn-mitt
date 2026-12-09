package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFavicon(t *testing.T) {
	w := httptest.NewRecorder()
	server(nil).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/favicon.svg", nil))
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/svg+xml" || !strings.HasPrefix(w.Body.String(), "<svg ") {
		t.Fatal("favicon did not serve the embedded SVG")
	}
}

func TestEvidence(t *testing.T) {
	for _, tc := range []struct {
		attempts       []string
		first, retries string
	}{{nil, "unknown", "unknown"}, {[]string{"fail", "fail", "pass"}, "fail", "2"}, {[]string{"pass"}, "pass", "0"}} {
		x := test{Suite: "e", Name: "x", Final: "pass", Attempts: tc.attempts}
		r := report{1, "lane", []test{x}}
		if r.validate() != nil || x.First() != tc.first || x.Retries() != tc.retries {
			t.Fatalf("unexpected evidence: %+v", tc)
		}
	}
}
func TestInconsistentReport(t *testing.T) {
	r := report{1, "lane", []test{{"suite", "test", "pass", []string{"fail"}}}}
	if r.validate() == nil {
		t.Fatal("accepted inconsistent attempts")
	}
}
