package iclouddrive

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

func (d *ICloudDrive) listFolder(ctx context.Context, drivewsID string) ([]driveItem, error) {
	payload := fmt.Sprintf(`[{"drivewsid":%q,"partialData":false}]`, drivewsID)
	resp, body, err := d.do(ctx, http.MethodPost, d.driveURL+"/retrieveItemDetailsInFolders", []byte(payload), map[string]string{"Content-Type": "text/plain"})
	if err != nil {
		return nil, fmt.Errorf("failed to list folder: %w", err)
	}
	if resp.StatusCode >= 400 {
		return nil, d.apiError(resp.StatusCode, body)
	}
	var result []driveItem
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if err := decoder.Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to parse folder response: %w", err)
	}
	if len(result) == 0 {
		return nil, errors.New("iCloud returned no folder content")
	}
	if result[0].Status != "" && result[0].Status != "OK" && len(result[0].Items) == 0 {
		return nil, fmt.Errorf("iCloud rejected the folder request: %s", result[0].Status)
	}
	return result[0].Items, nil
}

func (d *ICloudDrive) downloadURL(ctx context.Context, docwsID string) (string, error) {
	endpoint := d.docURL + "/ws/com.apple.CloudDocs/download/by_id?document_id=" + url.QueryEscape(docwsID)
	resp, body, err := d.do(ctx, http.MethodGet, endpoint, nil, nil)
	if err != nil {
		return "", fmt.Errorf("failed to get download URL: %w", err)
	}
	if resp.StatusCode >= 400 {
		if resp.StatusCode == http.StatusBadRequest {
			return "", errors.New("this file cannot be downloaded (it may be empty or still syncing)")
		}
		return "", d.apiError(resp.StatusCode, body)
	}
	var parsed downloadResp
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("failed to parse download URL: %w", err)
	}
	if parsed.DataToken != nil && parsed.DataToken.URL != "" {
		return parsed.DataToken.URL, nil
	}
	if parsed.PackageToken != nil && parsed.PackageToken.URL != "" {
		return parsed.PackageToken.URL, nil
	}
	return "", errors.New("iCloud returned no usable download URL")
}

func (d *ICloudDrive) apiError(status int, body []byte) error {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden, 421, 450:
		return errors.New("iCloud session expired: please save the storage again with a fresh cookie")
	}
	reason := shortReason(body)
	if reason == "" {
		reason = "unknown error"
	}
	return fmt.Errorf("iCloud API returned HTTP %d: %s", status, strings.TrimSpace(reason))
}
