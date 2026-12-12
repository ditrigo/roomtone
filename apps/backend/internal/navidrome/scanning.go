package navidrome

import (
	"context"
	"time"
)

type ScanStatus struct {
	Scanning    bool      `json:"scanning"`
	Count       int       `json:"count"`
	FolderCount int       `json:"folderCount"`
	LastScan    time.Time `json:"lastScan"`
	Error       string    `json:"error"`
	ScanType    string    `json:"scanType"`
}

func (c *Client) ScanStatus(ctx context.Context, auth Credentials) (ScanStatus, error) {
	return fetch[ScanStatus](ctx, c, auth, "getScanStatus", "scanStatus", nil)
}
