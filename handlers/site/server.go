package site

import (
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/web"

	"github.com/hudsonville-digital-foundry/slate-commerce/actions/redirects"
)

// The storefront runs next to Slate and is part of the store, so a pause
// doesn't stop these requests like it does with those to other services.
var transport = func() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = nil
	t.MaxIdleConnsPerHost = 64
	t.ResponseHeaderTimeout = 30 * time.Second

	return t
}()

// passOn lets the storefront's own server answer.
func passOn(r *web.Request, server *url.URL) *web.Response {
	proxy := &httputil.ReverseProxy{
		Transport: transport,
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(server)
			pr.Out.Host = pr.In.Host
			pr.Out.Header.Set("X-Forwarded-For", r.IP())
			pr.Out.Header.Set("X-Forwarded-Host", pr.In.Host)
			pr.Out.Header.Set("X-Forwarded-Proto", scheme(r))
			keepSignIn(pr.Out, config.From(r).Session.Cookie)
		},
		ModifyResponse: func(res *http.Response) error {
			if res.StatusCode != http.StatusNotFound {
				return nil
			}

			to, moved, err := redirects.Find(r, r.URL.RequestURI())
			if err != nil || !moved {
				return err
			}

			res.Body.Close()
			res.StatusCode, res.Status = http.StatusMovedPermanently, ""
			res.Header = http.Header{"Location": {to}, "Cache-Control": {cacheRedirect}}
			res.Body, res.ContentLength = http.NoBody, 0

			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, hr *http.Request, err error) {
			if hr.Context().Err() == nil {
				r.Report(err)
			}

			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Retry-After", "20")
			w.WriteHeader(http.StatusServiceUnavailable)
			io.WriteString(w, unavailable)
		},
	}

	return web.WrapHandler(proxy)(r)
}

// keepSignIn leaves out the cookies that sign staff in to Slate, which the
// storefront has no use for.
func keepSignIn(out *http.Request, session string) {
	cookies := out.Cookies()
	out.Header.Del("Cookie")

	for _, cookie := range cookies {
		if cookie.Name != session && cookie.Name != "XSRF-TOKEN" && !strings.HasPrefix(cookie.Name, "remember_") {
			out.AddCookie(cookie)
		}
	}
}

func scheme(r *web.Request) string {
	if r.IsSecure() {
		return "https"
	}

	return "http"
}

const unavailable = `<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width">
<meta http-equiv="refresh" content="20">
<title>Back in a moment</title>
<style>
:root { color-scheme: light dark; }
body { display: grid; place-content: center; min-height: 100vh; margin: 0; text-align: center; font: 1rem/1.5 system-ui, sans-serif; }
</style>
<h1>Back in a moment</h1>
<p>We can't show this page right now. It tries again by itself.</p>
</html>
`
