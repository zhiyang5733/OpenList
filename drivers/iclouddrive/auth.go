package iclouddrive

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/OpenListTeam/OpenList/v4/internal/op"
)

const (
	userAgent    = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4 Safari/605.1.15"
	buildVersion = "2642Build23"
	clientID     = "108e188b-f7d0-4088-8b57-6d0bfda33da7"
)

func (d *ICloudDrive) setupBase() string {
	if d.ChinaMainland {
		return "https://setup.icloud.com.cn/setup/ws/1"
	}
	return "https://setup.icloud.com/setup/ws/1"
}

func (d *ICloudDrive) homeURL() string {
	if d.ChinaMainland {
		return "https://www.icloud.com.cn"
	}
	return "https://www.icloud.com"
}

// validate checks the session with the browser cookie and returns the account and service endpoints
func (d *ICloudDrive) validate(ctx context.Context) error {
	resp, body, err := d.do(ctx, http.MethodPost, d.setupBase()+"/validate?clientBuildNumber="+buildVersion+"&clientMasteringNumber="+buildVersion+"&clientId="+clientID, "null", map[string]string{"Content-Type": "application/json"})
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("iCloud returned HTTP %d", resp.StatusCode)
	}
	var data map[string]interface{}
	if err := json.Unmarshal(body, &data); err != nil {
		return fmt.Errorf("failed to parse account info: %w", err)
	}
	if success, ok := data["success"].(bool); ok && !success {
		return fmt.Errorf("iCloud rejected this credential: %s", shortReason(body))
	}
	return d.applyData(data)
}

func (d *ICloudDrive) applyData(data map[string]interface{}) error {
	d.data = data
	services, _ := data["webservices"].(map[string]interface{})
	getURL := func(name string) string {
		item, _ := services[name].(map[string]interface{})
		if item == nil {
			return ""
		}
		value, _ := item["url"].(string)
		return strings.TrimRight(value, "/")
	}
	d.driveURL = getURL("drivews")
	d.docURL = getURL("docws")
	if d.driveURL == "" {
		return fmt.Errorf("iCloud Drive is not enabled for this Apple ID: open iCloud Drive once in the iCloud app or on icloud.com and retry")
	}
	if info, ok := data["dsInfo"].(map[string]interface{}); ok {
		if country, ok := info["countryCode"].(string); ok && country != "" {
			d.state.AccountCountry = country
		}
	}
	return nil
}

func (d *ICloudDrive) do(ctx context.Context, method, url string, payload interface{}, headers map[string]string) (*http.Response, []byte, error) {
	var reader io.Reader
	switch value := payload.(type) {
	case nil:
	case []byte:
		reader = bytes.NewReader(value)
	case string:
		reader = strings.NewReader(value)
	default:
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, nil, err
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Origin", d.homeURL())
	req.Header.Set("Referer", d.homeURL()+"/")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, nil, err
	}
	d.captureHeaders(resp.Header)
	return resp, body, nil
}

// captureHeaders stores the session credentials returned by Apple (the cookie jar keeps the cookies; this keeps the token)
func (d *ICloudDrive) captureHeaders(header http.Header) {
	if value := header.Get("X-Apple-Session-Token"); value != "" {
		d.state.SessionToken = value
	}
	if value := header.Get("X-Apple-TwoSV-Trust-Token"); value != "" {
		d.state.TrustToken = value
	}
	if value := header.Get("scnt"); value != "" {
		d.state.Scnt = value
	}
	if value := header.Get("X-Apple-ID-Session-Id"); value != "" {
		d.state.SessionID = value
	}
	if value := header.Get("X-Apple-ID-Account-Country"); value != "" {
		d.state.AccountCountry = value
	}
}

// syncState persists the cookie and session data so a restart does not require logging in again
func (d *ICloudDrive) syncState() {
	cookies := []storedCookie(nil)
	if d.jar != nil {
		cookies = d.jar.dump()
	}
	d.state.Cookies = cookies
	encoded, err := json.Marshal(d.state)
	if err != nil {
		return
	}
	d.State = string(encoded)
	op.MustSaveDriverStorage(d)
}

func shortReason(body []byte) string {
	text := strings.TrimSpace(string(body))
	var parsed map[string]interface{}
	if json.Unmarshal(body, &parsed) == nil {
		for _, key := range []string{"reason", "errorMessage", "errorReason", "error", "message"} {
			if value, ok := parsed[key].(string); ok && value != "" {
				return value
			}
		}
	}
	if len(text) > 200 {
		text = text[:200]
	}
	return text
}
