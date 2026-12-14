package navidrome

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"strconv"
	"strings"

	"roomtone/internal/model"
)

type playlist struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Owner     string  `json:"owner"`
	SongCount int     `json:"songCount"`
	CoverArt  string  `json:"coverArt"`
	Duration  float64 `json:"duration"`
	Changed   string  `json:"changed"`
	Songs     []song  `json:"entry"`
}

func (p playlist) summary(username string) model.Playlist {
	return model.Playlist{
		ID: p.ID, Name: p.Name, Owner: p.Owner, TrackCount: p.SongCount, ArtworkID: p.CoverArt,
		DurationMs: int64(p.Duration * 1000), Editable: strings.EqualFold(p.Owner, username),
	}
}

func (p playlist) detail(username string) model.PlaylistDetail {
	h := sha256.New()
	h.Write([]byte(p.Changed))
	h.Write([]byte{0})
	for _, s := range p.Songs {
		h.Write([]byte(s.ID))
		h.Write([]byte{0})
	}
	return model.PlaylistDetail{
		Playlist: p.summary(username), Tracks: convert(p.Songs, song.track), Revision: hex.EncodeToString(h.Sum(nil)),
	}
}

func (c *Client) ClearPlaylist(ctx context.Context, auth Credentials, current model.PlaylistDetail) (model.PlaylistDetail, error) {
	count := max(len(current.Tracks), current.TrackCount)
	if count == 0 {
		return current, nil
	}
	// createPlaylist with an existing ID and no songId leaves its entries intact.
	indexes := make([]string, count)
	for i := range indexes {
		indexes[i] = strconv.Itoa(i)
	}
	args := url.Values{"playlistId": {current.ID}, "songIndexToRemove": indexes}
	if _, err := fetch[struct{}](ctx, c, auth, "updatePlaylist", "", args); err != nil {
		return model.PlaylistDetail{}, err
	}
	return c.Playlist(ctx, auth, current.ID)
}

func (c *Client) Playlists(ctx context.Context, auth Credentials) ([]model.Playlist, error) {
	data, err := fetch[struct {
		Playlists []playlist `json:"playlist"`
	}](ctx, c, auth, "getPlaylists", "playlists", nil)
	return convert(data.Playlists, func(p playlist) model.Playlist { return p.summary(auth.Username) }), err
}

func (c *Client) Playlist(ctx context.Context, auth Credentials, id string) (model.PlaylistDetail, error) {
	data, err := fetch[playlist](ctx, c, auth, "getPlaylist", "playlist", idArgs(id))
	return data.detail(auth.Username), err
}

func (c *Client) SavePlaylist(ctx context.Context, auth Credentials, id, name string, tracks []string) (model.PlaylistDetail, error) {
	args := url.Values{"songId": tracks}
	if id != "" {
		args.Set("playlistId", id)
	} else {
		args.Set("name", name)
	}
	data, err := fetch[playlist](ctx, c, auth, "createPlaylist", "playlist", args)
	return data.detail(auth.Username), err
}

func (c *Client) RenamePlaylist(ctx context.Context, auth Credentials, id, name string) error {
	_, err := fetch[struct{}](ctx, c, auth, "updatePlaylist", "", url.Values{"playlistId": {id}, "name": {name}})
	return err
}

func (c *Client) AppendToPlaylist(ctx context.Context, auth Credentials, id string, tracks []string) error {
	_, err := fetch[struct{}](ctx, c, auth, "updatePlaylist", "", url.Values{"playlistId": {id}, "songIdToAdd": tracks})
	return err
}

func (c *Client) DeletePlaylist(ctx context.Context, auth Credentials, id string) error {
	_, err := fetch[struct{}](ctx, c, auth, "deletePlaylist", "", idArgs(id))
	return err
}
