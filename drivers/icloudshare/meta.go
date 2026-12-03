package icloudshare

import (
	"github.com/OpenListTeam/OpenList/v4/internal/driver"
	"github.com/OpenListTeam/OpenList/v4/internal/op"
)

type Addition struct {
	ShareLinks string `json:"share_links" type:"text" required:"true" help:"One iCloud share URL per line (single-file shares only)"`
}

var config = driver.Config{
	Name:        "iCloud Share",
	LocalSort:   true,
	NoUpload:    true,
	DefaultRoot: "/",
}

func init() {
	op.RegisterDriver(func() driver.Driver {
		return &ICloudShare{}
	})
}
