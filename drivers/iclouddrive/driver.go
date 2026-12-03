package iclouddrive

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	stdpath "path"
	"strings"
	"sync"
	"time"

	"github.com/OpenListTeam/OpenList/v4/internal/driver"
	"github.com/OpenListTeam/OpenList/v4/internal/model"
)

const (
	rootDrivewsID = "FOLDER::com.apple.CloudDocs::root"
	rootObjectID  = "FOLDER::com.apple.CloudDocs::root|root"
)

type ICloudDrive struct {
	model.Storage
	Addition

	mu       sync.Mutex
	client   *http.Client
	jar      *cookieJar
	state    sessionState
	data     map[string]interface{}
	driveURL string
	docURL   string
}

func (d *ICloudDrive) Config() driver.Config {
	return config
}

func (d *ICloudDrive) GetAddition() driver.Additional {
	return &d.Addition
}

// GetRoot returns the drive root so the user does not need to fill a root path
func (d *ICloudDrive) GetRoot(ctx context.Context) (model.Obj, error) {
	return &model.Object{
		ID:       rootObjectID,
		Path:     "/",
		Name:     "/",
		IsFolder: true,
	}, nil
}

func (d *ICloudDrive) Init(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.state = parseState(d.State)
	d.jar = newCookieJar(d.state.Cookies)
	d.client = &http.Client{
		Timeout:   90 * time.Second,
		Transport: &cookieTransport{base: http.DefaultTransport, jar: d.jar},
	}
	d.data = nil
	d.driveURL = ""
	d.docURL = ""

	if strings.TrimSpace(d.Cookie) != "" {
		cookies := parseCookieInput(d.Cookie)
		if len(cookies) == 0 {
			return errors.New("no cookie found in the pasted text: use \"Copy as cURL (bash)\" in the browser developer tools and paste the whole command")
		}
		domain := "icloud.com"
		if d.ChinaMainland {
			domain = "icloud.com.cn"
		}
		for i := range cookies {
			cookies[i].Domain = domain
		}
		d.jar.SetCookies("www."+domain, "/", cookies)
	}

	if d.jar.count() == 0 {
		return errors.New("no credential yet: log in to icloud.com in your browser and paste the cookie or the whole cURL command")
	}

	if err := d.validate(ctx); err != nil {
		if strings.TrimSpace(d.Cookie) != "" {
			return fmt.Errorf("cookie validation failed (%v): log in to icloud.com again and copy a fresh cookie", err)
		}
		return fmt.Errorf("saved session is no longer valid (%v): paste a fresh cookie and save", err)
	}
	d.syncState()
	return nil
}

func (d *ICloudDrive) Drop(ctx context.Context) error {
	return nil
}

func (d *ICloudDrive) List(ctx context.Context, dir model.Obj, args model.ListArgs) ([]model.Obj, error) {
	d.mu.Lock()
	drivewsID := rootDrivewsID
	if id := dir.GetID(); id != "" {
		if parent, _, ok := splitObjectID(id); ok && parent != "" {
			drivewsID = parent
		}
	}
	driveURL := d.driveURL
	d.mu.Unlock()
	if driveURL == "" {
		return nil, errors.New("storage is not logged in, please save it again")
	}

	items, err := d.listFolder(ctx, drivewsID)
	if err != nil {
		return nil, err
	}
	base := dir.GetPath()
	objs := make([]model.Obj, 0, len(items))
	for _, item := range items {
		name := itemName(item)
		if name == "" {
			continue
		}
		objs = append(objs, objectFromItem(item, stdpath.Join(base, name)))
	}
	return objs, nil
}

func (d *ICloudDrive) Link(ctx context.Context, file model.Obj, args model.LinkArgs) (*model.Link, error) {
	_, docwsID, ok := splitObjectID(file.GetID())
	if !ok || docwsID == "" {
		return nil, errors.New("invalid file id, refresh the folder and retry")
	}
	downloadURL, err := d.downloadURL(ctx, docwsID)
	if err != nil {
		return nil, err
	}
	expire := 10 * time.Minute
	return &model.Link{
		URL: downloadURL,
		Header: http.Header{
			"User-Agent": []string{userAgent},
			"Referer":    []string{d.homeURL() + "/"},
		},
		Expiration: &expire,
	}, nil
}

func itemName(item driveItem) string {
	name := item.Name
	if name == "" {
		return ""
	}
	extension := strings.TrimSpace(item.Extension)
	if extension != "" && !strings.HasSuffix(strings.ToLower(name), "."+strings.ToLower(extension)) {
		name += "." + extension
	}
	return name
}

func objectFromItem(item driveItem, path string) model.Obj {
	modified := parseAppleTime(item.DateModified)
	if modified.IsZero() {
		modified = parseAppleTime(item.DateChanged)
	}
	if modified.IsZero() {
		modified = parseAppleTime(item.DateCreated)
	}
	return &model.Object{
		ID:       item.DrivewsID + "|" + item.DocwsID,
		Path:     path,
		Name:     stdpath.Base(path),
		Size:     toInt64(item.Size),
		Modified: modified,
		IsFolder: !strings.EqualFold(item.Type, "FILE"),
	}
}

func splitObjectID(id string) (string, string, bool) {
	if id == "" {
		return "", "", false
	}
	parent, doc, ok := strings.Cut(id, "|")
	if !ok {
		return id, "", true
	}
	return parent, doc, true
}

func parseAppleTime(value string) time.Time {
	if value == "" {
		return time.Time{}
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05Z0700", "2006-01-02T15:04:05"} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed
		}
	}
	return time.Time{}
}

func toInt64(value interface{}) int64 {
	switch typed := value.(type) {
	case nil:
		return 0
	case float64:
		return int64(typed)
	case int64:
		return int64(typed)
	case int:
		return int64(typed)
	case json.Number:
		if n, err := typed.Int64(); err == nil {
			return n
		}
		return 0
	case string:
		var result int64
		for _, ch := range typed {
			if ch < '0' || ch > '9' {
				return 0
			}
			result = result*10 + int64(ch-'0')
		}
		return result
	}
	return 0
}

var _ driver.Driver = (*ICloudDrive)(nil)
var _ driver.GetRooter = (*ICloudDrive)(nil)
