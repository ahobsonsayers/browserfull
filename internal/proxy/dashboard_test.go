package proxy

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestDashboardPresentsLoopback(t *testing.T) {
	seen := make(chan *http.Request, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		seen <- r.Clone(r.Context())
	}))
	defer upstream.Close()

	target, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}

	front := httptest.NewServer(dashboardProxy(target))
	defer front.Close()

	req, err := http.NewRequest(http.MethodGet, front.URL+"/api/sessions", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "browser.example.com"
	req.Header.Set("Origin", "https://browser.example.com")
	req.Header.Set("Referer", "https://browser.example.com/")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	got := <-seen
	if got.Host != target.Host {
		t.Errorf("upstream Host = %q, want %q", got.Host, target.Host)
	}
	if v := got.Header.Get("Origin"); v != target.String() {
		t.Errorf("upstream Origin = %q, want %q", v, target.String())
	}
	if v := got.Header.Get("Referer"); v != target.String()+"/" {
		t.Errorf("upstream Referer = %q, want %q", v, target.String()+"/")
	}
}
