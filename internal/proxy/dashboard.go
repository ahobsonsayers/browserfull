package proxy

import (
	"net/http"
	"net/http/httputil"
	"net/url"
)

// Dashboard returns a reverse proxy to the
// agent-browser dashboard on 127.0.0.1:4848.
func Dashboard() http.Handler {
	return dashboardProxy(&url.URL{Scheme: "http", Host: "127.0.0.1:4848"})
}

func dashboardProxy(target *url.URL) http.Handler {
	return &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target) // clears Out.Host
			pr.Out.Header.Set("Origin", target.String())
			pr.Out.Header.Set("Referer", target.String()+"/")
		},
	}
}
