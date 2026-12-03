package icloudshare

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	stdpath "path"
	"strings"
	"sync"
	"time"

	"github.com/OpenListTeam/OpenList/v4/internal/driver"
	"github.com/OpenListTeam/OpenList/v4/internal/model"
)

const (
	// CloudKit public database share resolve endpoint (the one the iCloud share page calls)
	resolveAPI = "https://ckdatabasews.icloud.com/database/1/com.apple.clouddocs/production/public/records/resolve"
	buildVer   = "2642Build23"
	clientID   = "e3bce9fb-93ae-4fe8-a722-ce492ab89de7"
	userAgent  = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4 Safari/605.1.15"
)

type ICloudShare struct {
	model.Storage
	Addition

	mu    sync.RWMutex
	items []*shareItem
}

func (d *ICloudShare) Config() driver.Config {
	return config
}

func (d *ICloudShare) GetAddition() driver.Additional {
	return &d.Addition
}

// GetRoot returns the root so no root path field is needed
func (d *ICloudShare) GetRoot(ctx context.Context) (model.Obj, error) {
	return &model.Object{Path: "/", Name: "/", IsFolder: true}, nil
}

func (d *ICloudShare) Init(ctx context.Context) error {
	links := parseLinks(d.ShareLinks)
	if len(links) == 0 {
		return errors.New("at least one iCloud share link is required")
	}
	items := make([]*shareItem, 0, len(links))
	var firstErr error
	for _, link := range links {
		token, err := parseToken(link)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		item, err := d.fetchShare(ctx, token)
		if err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("failed to resolve %s: %w", token, err)
			}
			continue
		}
		items = append(items, item)
	}
	if len(items) == 0 {
		if firstErr == nil {
			firstErr = errors.New("no usable iCloud share could be resolved")
		}
		return firstErr
	}
	dedupeNames(items)
	d.mu.Lock()
	d.items = items
	d.mu.Unlock()
	return nil
}

func (d *ICloudShare) Drop(ctx context.Context) error {
	d.mu.Lock()
	d.items = nil
	d.mu.Unlock()
	return nil
}

func (d *ICloudShare) List(ctx context.Context, dir model.Obj, args model.ListArgs) ([]model.Obj, error) {
	items := d.snapshot()
	if len(items) == 0 {
		return nil, errors.New("no share content resolved yet, check the share links and reload the storage")
	}

	if isRoot(dir.GetPath()) {
		// with a single share, list the file directly instead of adding one more folder level
		if len(items) == 1 {
			item := items[0]
			if item.isFolder {
				return []model.Obj{&model.Object{
					ID:       "folder:" + item.token,
					Path:     "/" + item.name,
					Name:     item.name,
					IsFolder: true,
					Modified: unixTime(item.modified),
				}}, nil
			}
			return []model.Obj{d.fileObj(item, "/"+item.name)}, nil
		}
		objs := make([]model.Obj, 0, len(items))
		for _, item := range items {
			objs = append(objs, &model.Object{
				ID:       "folder:" + item.token,
				Path:     "/" + item.name,
				Name:     item.name,
				IsFolder: true,
				Modified: unixTime(item.modified),
			})
		}
		return objs, nil
	}

	item := d.itemOf(dir)
	if item == nil {
		return nil, fmt.Errorf("no share entry for path %s", dir.GetPath())
	}
	if item.isFolder {
		return nil, errors.New(folderUnsupported(item.name))
	}
	return []model.Obj{d.fileObj(item, stdpath.Join(dir.GetPath(), item.name))}, nil
}

func (d *ICloudShare) Link(ctx context.Context, file model.Obj, args model.LinkArgs) (*model.Link, error) {
	item := d.itemOf(file)
	if item == nil {
		return nil, fmt.Errorf("no share entry for file %s", file.GetName())
	}
	if item.isFolder {
		return nil, errors.New(folderUnsupported(item.name))
	}

	// download URLs are short-lived (about one day), so resolve again on every Link call
	if fresh, err := d.fetchShare(ctx, item.token); err == nil && fresh.rawURL != "" {
		item = fresh
	}
	if item.rawURL == "" {
		return nil, errors.New("no download URL returned, the share may have expired or been revoked")
	}

	downloadURL := strings.ReplaceAll(item.rawURL, "${f}", url.PathEscape(file.GetName()))
	if !strings.Contains(item.rawURL, "${f}") {
		downloadURL = item.rawURL
	}
	expire := 10 * time.Minute
	return &model.Link{
		URL: downloadURL,
		Header: http.Header{
			"User-Agent": []string{userAgent},
			"Referer":    []string{"https://www.icloud.com/"},
		},
		Expiration: &expire,
	}, nil
}

func (d *ICloudShare) snapshot() []*shareItem {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return append([]*shareItem(nil), d.items...)
}

func (d *ICloudShare) itemOf(obj model.Obj) *shareItem {
	id := strings.TrimPrefix(obj.GetID(), "folder:")
	items := d.snapshot()
	for _, item := range items {
		if item.token == id {
			return item
		}
	}
	// fallback: match by the first path segment
	name := strings.Trim(strings.SplitN(strings.Trim(obj.GetPath(), "/"), "/", 2)[0], " ")
	for _, item := range items {
		if item.name == name {
			return item
		}
	}
	return nil
}

func (d *ICloudShare) fileObj(item *shareItem, path string) model.Obj {
	return &model.Object{
		ID:       item.token,
		Path:     path,
		Name:     item.name,
		Size:     item.size,
		Modified: unixTime(item.modified),
	}
}

var _ driver.Driver = (*ICloudShare)(nil)
