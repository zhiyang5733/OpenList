package iclouddrive

// data structures of the iCloud Drive API

type driveItem struct {
	DrivewsID    string      `json:"drivewsid"`
	DocwsID      string      `json:"docwsid"`
	Zone         string      `json:"zone"`
	Name         string      `json:"name"`
	Type         string      `json:"type"`
	Extension    string      `json:"extension"`
	Size         interface{} `json:"size"`
	DateCreated  string      `json:"dateCreated"`
	DateModified string      `json:"dateModified"`
	DateChanged  string      `json:"dateChanged"`
	Status       string      `json:"status"`
	Items        []driveItem `json:"items"`
}

type downloadToken struct {
	URL string `json:"url"`
}

type downloadResp struct {
	DocumentID   string         `json:"document_id"`
	DataToken    *downloadToken `json:"data_token"`
	PackageToken *downloadToken `json:"package_token"`
}
