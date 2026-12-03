package icloudshare

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

var httpClient = &http.Client{Timeout: 30 * time.Second}

func (d *ICloudShare) resolve(ctx context.Context, token string) (*ckResult, error) {
	payload := fmt.Sprintf(`{"shortGUIDs":[{"value":%q,"shouldFetchRootRecord":true}]}`, token)
	query := url.Values{}
	query.Set("sharing_url_key", token)
	query.Set("clientBuildNumber", buildVer)
	query.Set("clientMasteringNumber", buildVer)
	query.Set("clientId", clientID)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, resolveAPI+"?"+query.Encode(), strings.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "text/plain")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("iCloud request failed: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("iCloud API returned HTTP %d: %s", resp.StatusCode, trimBody(body))
	}

	var out ckResolveResp
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("failed to parse iCloud response: %w", err)
	}
	if len(out.Results) == 0 {
		return nil, errors.New("share link is invalid or has been revoked")
	}
	result := out.Results[0]
	if result.RequireAppleLogin {
		return nil, errors.New("this share requires an Apple ID login")
	}
	if result.RootRecord == nil || result.RootRecord.Deleted {
		return nil, errors.New("share is empty, deleted, or the link is wrong")
	}
	return &result, nil
}

func (d *ICloudShare) fetchShare(ctx context.Context, token string) (*shareItem, error) {
	result, err := d.resolve(ctx, token)
	if err != nil {
		return nil, err
	}
	record := result.RootRecord

	item := &shareItem{token: token}
	base, ok := decodeName(fieldString(record, "encryptedBasename"))
	if !ok || base == "" {
		base = "iCloudFile_" + shortToken(token)
	}
	base = sanitizeName(base)
	ext := sanitizeName(fieldString(record, "extension"))

	asset, _ := record.asset("fileContent")
	item.rawURL = asset.DownloadURL
	item.size = fieldInt64(record, "size")
	if item.size == 0 {
		item.size = asset.Size
	}
	item.modified = fieldInt64(record, "mtime")

	if item.rawURL == "" {
		// no fileContent.downloadURL means the root record is a folder, not a file
		item.isFolder = true
		item.name = base
		return item, nil
	}

	if ext != "" && !strings.HasSuffix(strings.ToLower(base), "."+strings.ToLower(ext)) {
		base += "." + ext
	}
	item.name = base
	return item, nil
}

func fieldString(record *ckRecord, key string) string {
	field, ok := record.Fields[key]
	if !ok {
		return ""
	}
	if value, ok := field.Value.(string); ok {
		return value
	}
	return ""
}

func fieldInt64(record *ckRecord, key string) int64 {
	field, ok := record.Fields[key]
	if !ok {
		return 0
	}
	switch value := field.Value.(type) {
	case float64:
		return int64(value)
	case int64:
		return value
	case json.Number:
		if i, err := value.Int64(); err == nil {
			return i
		}
	}
	return 0
}

func (record *ckRecord) asset(key string) (ckAsset, bool) {
	field, ok := record.Fields[key]
	if !ok {
		return ckAsset{}, false
	}
	raw, err := json.Marshal(field.Value)
	if err != nil {
		return ckAsset{}, false
	}
	var asset ckAsset
	if err := json.Unmarshal(raw, &asset); err != nil {
		return ckAsset{}, false
	}
	return asset, true
}

// decodeName turns the CloudKit encryptedBasename into the file name.
// For public shares this field is just base64 of the plain name, not real encryption.
func decodeName(value string) (string, bool) {
	if value == "" {
		return "", false
	}
	encodings := []*base64.Encoding{
		base64.StdEncoding, base64.RawStdEncoding,
		base64.URLEncoding, base64.RawURLEncoding,
	}
	for _, encoding := range encodings {
		if decoded, err := encoding.DecodeString(value); err == nil {
			name := string(decoded)
			if name != "" && utf8.ValidString(name) {
				return name, true
			}
		}
	}
	return "", false
}

func parseLinks(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == '\n' || r == '\r' || r == ',' || r == ' ' || r == '\t'
	})
	links := make([]string, 0, len(fields))
	for _, field := range fields {
		if strings.TrimSpace(field) != "" {
			links = append(links, strings.TrimSpace(field))
		}
	}
	return links
}

// parseToken accepts a full share URL, a URL with query parameters, or a bare share id
func parseToken(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", errors.New("empty share link")
	}
	if index := strings.Index(value, "iclouddrive/"); index >= 0 {
		value = value[index+len("iclouddrive/"):]
	} else if strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://") {
		parsed, err := url.Parse(value)
		if err != nil {
			return "", fmt.Errorf("cannot parse link %s", raw)
		}
		value = strings.Trim(parsed.Path, "/")
		if index := strings.LastIndex(value, "/"); index >= 0 {
			value = value[index+1:]
		}
	}
	for _, separator := range []string{"?", "#", "/"} {
		if index := strings.Index(value, separator); index >= 0 {
			value = value[:index]
		}
	}
	value = strings.TrimSpace(value)
	if len(value) < 8 {
		return "", fmt.Errorf("cannot find a share id in %s", raw)
	}
	return value, nil
}

func sanitizeName(name string) string {
	name = strings.TrimSpace(name)
	name = strings.ReplaceAll(name, "/", "_")
	name = strings.ReplaceAll(name, "\\", "_")
	name = strings.ReplaceAll(name, "\x00", "")
	if len(name) > 200 {
		name = name[:200]
	}
	return name
}

func dedupeNames(items []*shareItem) {
	seen := make(map[string]int, len(items))
	for _, item := range items {
		base := item.name
		seen[base]++
		if seen[base] > 1 {
			item.name = fmt.Sprintf("%s (%d)", base, seen[base])
		}
	}
}

func unixTime(seconds int64) time.Time {
	if seconds <= 0 {
		return time.Time{}
	}
	return time.Unix(seconds, 0)
}

func shortToken(token string) string {
	if len(token) > 6 {
		return token[:6]
	}
	return token
}

func trimBody(body []byte) string {
	text := strings.TrimSpace(string(body))
	if len(text) > 300 {
		text = text[:300]
	}
	return text
}

func folderUnsupported(name string) string {
	return fmt.Sprintf("\"%s\" is an iCloud folder share. Apple does not allow anonymous browsing or zipping of folder shares without an Apple ID, so this driver only supports single-file shares (zip, video, documents, ...).", name)
}

func isRoot(path string) bool {
	trimmed := strings.Trim(path, "/")
	return trimmed == "" || trimmed == "."
}
