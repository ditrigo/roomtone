package navidrome

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
)

const ManagedLibraryPath = "/imports"

type importLibrary struct {
	ID              int    `json:"id,omitempty"`
	Name            string `json:"name"`
	Path            string `json:"path"`
	DefaultNewUsers bool   `json:"defaultNewUsers"`
}

func (c *Client) EnsureImportLibrary(ctx context.Context, token string) (int, error) {
	var libraries []importLibrary
	if err := c.NativeRequest(ctx, http.MethodGet, "/api/library", token, nil, &libraries); err != nil {
		return 0, err
	}
	var id int
	for _, library := range libraries {
		if library.Path == ManagedLibraryPath {
			id = library.ID
			break
		}
	}
	if id == 0 {
		var created struct {
			ID json.Number `json:"id"`
		}
		err := c.NativeRequest(ctx, http.MethodPost, "/api/library", token, importLibrary{
			Name: "Roomtone imports", Path: ManagedLibraryPath, DefaultNewUsers: true,
		}, &created)
		if err != nil {
			return 0, err
		}
		id, err = strconv.Atoi(created.ID.String())
		if err != nil {
			return 0, err
		}
	}
	if id <= 0 {
		return 0, errors.New("music service did not return an import library ID")
	}

	return id, nil
}

func (c *Client) ShareImportLibrary(ctx context.Context, token string, libraryID int) error {
	var users []struct {
		ID      string `json:"id"`
		IsAdmin bool   `json:"isAdmin"`
	}
	if err := c.NativeRequest(ctx, http.MethodGet, "/api/user", token, nil, &users); err != nil {
		return err
	}
	for _, user := range users {
		if user.IsAdmin {
			continue
		}
		endpoint := "/api/user/" + url.PathEscape(user.ID) + "/library"
		var accessible []importLibrary
		if err := c.NativeRequest(ctx, http.MethodGet, endpoint, token, nil, &accessible); err != nil {
			return err
		}
		var ids []int
		var usesDefault, alreadyGranted bool
		for _, library := range accessible {
			usesDefault = usesDefault || library.ID == 1
			alreadyGranted = alreadyGranted || library.ID == libraryID
			ids = append(ids, library.ID)
		}
		if usesDefault && !alreadyGranted {
			input := map[string][]int{"libraryIds": append(ids, libraryID)}
			if err := c.NativeRequest(ctx, http.MethodPut, endpoint, token, input, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *Client) ImportedTrackID(ctx context.Context, token string, libraryID int, path string) (string, error) {
	query := url.Values{"library_id": {strconv.Itoa(libraryID)}, "path": {path}, "_start": {"0"}, "_end": {"5"}}
	var tracks []struct {
		ID      string `json:"id"`
		Path    string `json:"path"`
		Missing bool   `json:"missing"`
	}
	if err := c.NativeRequest(ctx, http.MethodGet, "/api/song?"+query.Encode(), token, nil, &tracks); err != nil {
		return "", err
	}
	for _, track := range tracks {
		if track.Path == path && !track.Missing {
			return track.ID, nil
		}
	}
	return "", nil
}

func (c *Client) StartImportScan(ctx context.Context, auth Credentials, libraryID int, folders []string) error {
	args := url.Values{}
	for _, folder := range folders {
		args.Add("target", strconv.Itoa(libraryID)+":"+folder)
	}
	_, err := fetch[struct{}](ctx, c, auth, "startScan", "", args)
	return err
}
