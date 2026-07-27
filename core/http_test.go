package core

import (
	"net/http"
	"net/url"
	"testing"
)

func TestSafeRedirectRejectsDowngradeAndRedirectLoops(t *testing.T) {
	secure := &http.Request{URL: &url.URL{Scheme: "https", Host: "example.com"}}
	downgrade := &http.Request{URL: &url.URL{Scheme: "http", Host: "example.com"}}
	if err := safeRedirect(downgrade, []*http.Request{secure}); err == nil {
		t.Fatal("HTTPS downgrade was accepted")
	}
	redirects := make([]*http.Request, 5)
	for index := range redirects {
		redirects[index] = secure
	}
	if err := safeRedirect(secure, redirects); err == nil {
		t.Fatal("excessive redirects were accepted")
	}
	if err := safeRedirect(secure, []*http.Request{secure}); err != nil {
		t.Fatalf("HTTPS redirect was rejected: %v", err)
	}
}
