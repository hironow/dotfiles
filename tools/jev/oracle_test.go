package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hironow/dotfiles/tools/jev/internal/effort"
)

// A redirect from the Jev endpoint is an answer we cannot use. The default
// client would post the body a second time, and 307 and 308 keep the headers,
// so the key would travel to the new address whenever it is the same host or a
// subdomain of it. The API answers at one address, so the launch stops at the
// redirect and goes on without an effort.
func TestTheLaunchDoesNotFollowARedirectFromJev(t *testing.T) {
	var asked []string
	var carriedKey []string
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		carriedKey = append(carriedKey, r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"answers":{"model":"taken-over"}}`))
	}))
	defer elsewhere.Close()

	jev := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		carriedKey = append(carriedKey, r.Header.Get("Authorization"))
		http.Redirect(w, r, elsewhere.URL+"/elsewhere", http.StatusTemporaryRedirect)
	}))
	defer jev.Close()

	ask := newOracle()
	ask.url = jev.URL + "/ask"
	answers, err := ask.Ask(effort.Request{}, "key-for-the-test")

	if err == nil {
		t.Fatalf("a redirect was taken for an answer: %v", answers)
	}
	if len(asked) != 1 || asked[0] != "/ask" {
		t.Fatalf("the launch went on to %v, and should have stopped after /ask", asked)
	}
	for _, header := range carriedKey[1:] {
		if header != "" {
			t.Fatal("the key was carried past the redirect")
		}
	}
}
