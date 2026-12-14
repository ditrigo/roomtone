package model

import "time"

type ImportResult struct {
	PlaylistStatus string    `json:"playlistStatus,omitempty"`
	ID             string    `json:"id"`
	FileName       string    `json:"fileName"`
	Status         string    `json:"status"`
	CreatedAt      time.Time `json:"createdAt"`
	TrackID        string    `json:"trackId,omitempty"`
	ErrorCode      string    `json:"errorCode,omitempty"`
	Duplicate      bool      `json:"duplicate,omitempty"`
}
