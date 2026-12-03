package iclouddrive

import (
	"net/http"
	"strings"
)

// cookieTransport builds the Cookie header directly from the jar.
// The default net/http cookie serializer drops Apple's quoted values, which makes
// iCloud treat the request as unauthenticated (421 / missing X-APPLE-WEBAUTH-USER cookie).
type cookieTransport struct {
	base http.RoundTripper
	jar  *cookieJar
}

func (t *cookieTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	host := req.URL.Hostname()
	path := req.URL.Path
	if header := t.jar.rawHeader(host, path); header != "" {
		cloned := req.Clone(req.Context())
		cloned.Header.Set("Cookie", header)
		req = cloned
	}
	resp, err := t.base.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	if cookies := resp.Cookies(); len(cookies) > 0 {
		stored := make([]storedCookie, 0, len(cookies))
		for _, cookie := range cookies {
			stored = append(stored, storedCookie{
				Name:   cookie.Name,
				Value:  cookie.Value,
				Domain: cookie.Domain,
				Path:   cookie.Path,
			})
		}
		t.jar.SetCookies(host, path, stored)
	}
	return resp, nil
}

// rawHeader builds a browser-like Cookie header, keeping original values and adding quotes when needed
func (j *cookieJar) rawHeader(host, path string) string {
	cookies := j.Cookies(host, path)
	if len(cookies) == 0 {
		return ""
	}
	parts := make([]string, 0, len(cookies))
	for _, cookie := range cookies {
		parts = append(parts, cookie.Name+"="+quoteCookieValue(cookie.Value))
	}
	return strings.Join(parts, "; ")
}

func quoteCookieValue(value string) string {
	if value == "" {
		return value
	}
	if strings.HasPrefix(value, "\"") {
		return value
	}
	if strings.ContainsAny(value, " ,;") {
		return "\"" + value + "\""
	}
	return value
}
