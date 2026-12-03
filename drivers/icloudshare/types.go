package icloudshare

// response types of the CloudKit public share resolve API (only fields used by the driver)

type ckField struct {
	Value interface{} `json:"value"`
	Type  string      `json:"type"`
}

type ckAsset struct {
	DownloadURL  string `json:"downloadURL"`
	Size         int64  `json:"size"`
	FileChecksum string `json:"fileChecksum"`
}

type ckRecord struct {
	RecordName string             `json:"recordName"`
	RecordType string             `json:"recordType"`
	Fields     map[string]ckField `json:"fields"`
	Deleted    bool               `json:"deleted"`
}

type ckResult struct {
	ShortGUID struct {
		Value                 string `json:"value"`
		ShouldFetchRootRecord bool   `json:"shouldFetchRootRecord"`
	} `json:"shortGUID"`
	ContainerIdentifier string    `json:"containerIdentifier"`
	Environment         string    `json:"environment"`
	DatabaseScope       string    `json:"databaseScope"`
	RootRecordName      string    `json:"rootRecordName"`
	RootRecord          *ckRecord `json:"rootRecord"`
	RequireAppleLogin   bool      `json:"requireAppleLogin"`
	MinimallyResolved   bool      `json:"minimallyResolved"`
}

type ckResolveResp struct {
	Results []ckResult `json:"results"`
}

// shareItem is one share entry kept by the driver
type shareItem struct {
	token    string
	name     string
	size     int64
	modified int64
	isFolder bool
	rawURL   string // download URL containing the ${f} placeholder
	err      string // describes what went wrong with this entry (e.g. folder shares unsupported)
}
