package iclouddrive

import (
	"github.com/OpenListTeam/OpenList/v4/internal/driver"
	"github.com/OpenListTeam/OpenList/v4/internal/op"
)

type Addition struct {
	Cookie        string `json:"cookie" type:"text" required:"true" help:"Paste the whole browser command copied with Copy as cURL (bash) from a logged-in icloud.com session"`
	ChinaMainland bool   `json:"china_mainland" help:"Enable for Apple IDs registered in mainland China (icloud.com.cn)"`
	State         string `json:"state" type:"text" help:"Saved automatically, do not edit"`
}

var config = driver.Config{
	Name:        "iCloud Drive",
	LocalSort:   true,
	NoUpload:    true,
	DefaultRoot: "/",
}

func init() {
	op.RegisterDriver(func() driver.Driver {
		return &ICloudDrive{}
	})
}
