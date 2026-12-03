package iclouddrive

import (
	"encoding/json"
	"strings"
	"sync"
	"time"
)

// sessionState is the login state persisted across restarts
type sessionState struct {
	SessionToken   string         `json:"session_token,omitempty"`
	TrustToken     string         `json:"trust_token,omitempty"`
	Scnt           string         `json:"scnt,omitempty"`
	SessionID      string         `json:"session_id,omitempty"`
	AccountCountry string         `json:"account_country,omitempty"`
	Cookies        []storedCookie `json:"cookies,omitempty"`
}

type storedCookie struct {
	Name    string `json:"name"`
	Value   string `json:"value"`
	Domain  string `json:"domain"`
	Path    string `json:"path"`
	Expires int64  `json:"expires,omitempty"`
}

// cookieJar is a serializable cookie container (net/http/cookiejar cannot export its contents)
type cookieJar struct {
	mu      sync.Mutex
	cookies map[string]storedCookie
}

func newCookieJar(cookies []storedCookie) *cookieJar {
	jar := &cookieJar{cookies: make(map[string]storedCookie)}
	for _, cookie := range cookies {
		if cookie.Name == "" {
			continue
		}
		jar.cookies[cookieKey(cookie)] = cookie
	}
	return jar
}

func cookieKey(cookie storedCookie) string {
	return cookie.Domain + "|" + cookie.Path + "|" + cookie.Name
}

func normalizeDomain(domain string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(domain)), ".")
}

func (j *cookieJar) SetCookies(urlHost, urlPath string, cookies []storedCookie) {
	j.mu.Lock()
	defer j.mu.Unlock()
	for _, cookie := range cookies {
		domain := normalizeDomain(cookie.Domain)
		if domain == "" {
			domain = normalizeDomain(urlHost)
		}
		path := cookie.Path
		if path == "" {
			path = "/"
		}
		if cookie.Expires > 0 && cookie.Expires < time.Now().Unix() {
			delete(j.cookies, cookieKey(storedCookie{Domain: domain, Path: path, Name: cookie.Name}))
			continue
		}
		cookie.Domain = domain
		cookie.Path = path
		j.cookies[cookieKey(cookie)] = cookie
	}
}

func (j *cookieJar) Cookies(host, path string) []storedCookie {
	j.mu.Lock()
	defer j.mu.Unlock()
	host = normalizeDomain(host)
	result := make([]storedCookie, 0, len(j.cookies))
	now := time.Now().Unix()
	for _, cookie := range j.cookies {
		if cookie.Expires > 0 && cookie.Expires < now {
			continue
		}
		if cookie.Domain != host && !strings.HasSuffix(host, "."+cookie.Domain) {
			continue
		}
		if !strings.HasPrefix(path, cookie.Path) {
			continue
		}
		result = append(result, cookie)
	}
	return result
}

func (j *cookieJar) dump() []storedCookie {
	j.mu.Lock()
	defer j.mu.Unlock()
	result := make([]storedCookie, 0, len(j.cookies))
	for _, cookie := range j.cookies {
		result = append(result, cookie)
	}
	return result
}

func (j *cookieJar) count() int {
	j.mu.Lock()
	defer j.mu.Unlock()
	return len(j.cookies)
}

func parseState(raw string) sessionState {
	var state sessionState
	if strings.TrimSpace(raw) == "" {
		return state
	}
	if err := json.Unmarshal([]byte(raw), &state); err != nil {
		return sessionState{}
	}
	return state
}

// parseCookieHeader parses a "name=value; name2=value2" cookie string copied from the browser
func parseCookieHeader(header string) []storedCookie {
	result := make([]storedCookie, 0, 8)
	for _, part := range strings.Split(header, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, value, ok := strings.Cut(part, "=")
		if !ok || strings.TrimSpace(name) == "" {
			continue
		}
		result = append(result, storedCookie{
			Name:   strings.TrimSpace(name),
			Value:  strings.TrimSpace(value),
			Domain: "icloud.com",
			Path:   "/",
		})
	}
	return result
}

// parseCookieInput accepts three kinds of input:
//  1. a plain Cookie header: X-APPLE-WEBAUTH-USER=...; X-APPLE-WEBAUTH-TOKEN=...
//  2. a whole browser "Copy as cURL" command
//  3. curl -b 'name=value; ...'
func parseCookieInput(raw string) []storedCookie {
	text := strings.TrimSpace(raw)
	if text == "" {
		return nil
	}
	lower := strings.ToLower(text)
	if strings.Contains(lower, "curl ") {
		if header := extractBetween(text, "cookie:", "\n"); header != "" {
			return parseCookieHeader(header)
		}
		if header := extractHeaderValue(text, "cookie"); header != "" {
			return parseCookieHeader(header)
		}
		if header := extractBetween(text, "-b '", "'"); header != "" {
			return parseCookieHeader(header)
		}
	}
	// fallback: take everything after "cookie:" (works for both the bash and cmd variants of Copy as cURL)
	if index := strings.Index(lower, "cookie:"); index >= 0 {
		rest := text[index+len("cookie:"):]
		if stop := strings.IndexAny(rest, "\n\"'^"); stop >= 0 {
			rest = rest[:stop]
		}
		if cookies := parseCookieHeader(strings.TrimSpace(rest)); len(cookies) > 0 {
			return cookies
		}
	}
	if strings.HasPrefix(lower, "cookie:") {
		text = strings.TrimSpace(text[len("cookie:"):])
	}
	return parseCookieHeader(text)
}

// extractBetween returns the text after start and before the end of line or end (used for -H 'cookie: ...')
func extractBetween(text, start, end string) string {
	index := strings.Index(strings.ToLower(text), strings.ToLower(start))
	if index < 0 {
		return ""
	}
	rest := text[index+len(start):]
	if end != "" {
		if stop := strings.Index(rest, end); stop >= 0 {
			rest = rest[:stop]
		}
	}
	// strip only shell single quotes, keep the double quotes that belong to cookie values
	return strings.Trim(strings.TrimSpace(rest), "'")
}

// extractHeaderValue extracts a header value from the -H/--header arguments of a cURL command
func extractHeaderValue(text, name string) string {
	lower := strings.ToLower(text)
	pattern := "-h "
	for {
		index := strings.Index(lower, pattern)
		if index < 0 {
			return ""
		}
		rest := text[index+len(pattern):]
		rest = strings.TrimLeft(rest, " ")
		if len(rest) == 0 {
			return ""
		}
		quote := rest[0]
		if quote != '\'' && quote != '"' {
			return ""
		}
		rest = rest[1:]
		stop := strings.IndexByte(rest, quote)
		if stop < 0 {
			return ""
		}
		value := rest[:stop]
		key, headerValue, ok := strings.Cut(value, ":")
		if ok && strings.EqualFold(strings.TrimSpace(key), name) {
			return strings.TrimSpace(headerValue)
		}
		lower = lower[index+len(pattern):]
		text = text[index+len(pattern):]
	}
}
