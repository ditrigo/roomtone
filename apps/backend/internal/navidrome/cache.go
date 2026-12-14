package navidrome

import (
	"context"
	"crypto/sha256"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type indexEntry[T any] struct {
	done    chan struct{}
	expires time.Time
	items   T
	err     error
}

type catalogKey struct {
	username  string
	password  [sha256.Size]byte
	libraries string
}

type accountCache[T any] struct {
	mu      sync.Mutex
	entries map[catalogKey]*indexEntry[T]
}

func (c *Client) catalogKey(ctx context.Context, auth Credentials) (catalogKey, error) {
	// Even a cached page must respect permission changes made directly in Navidrome.
	// This lightweight request also checks the stored engine credentials.
	folders, err := fetch[struct {
		Items []struct {
			ID int `json:"id"`
		} `json:"musicFolder"`
	}](ctx, c, auth, "getMusicFolders", "musicFolders", nil)
	if err != nil {
		return catalogKey{}, err
	}
	ids := make([]int, 0, len(folders.Items))
	for _, folder := range folders.Items {
		ids = append(ids, folder.ID)
	}
	slices.Sort(ids)
	var scope strings.Builder
	for _, id := range ids {
		scope.WriteString(strconv.Itoa(id))
		scope.WriteByte(',')
	}
	return catalogKey{username: auth.Username, password: sha256.Sum256([]byte(auth.Password)), libraries: scope.String()}, nil
}

func (i *accountCache[T]) get(ctx context.Context, auth Credentials, key catalogKey, fetch func(context.Context, Credentials) (T, error)) (T, error) {
	i.mu.Lock()
	now := time.Now()
	if entry := i.entries[key]; entry != nil && now.Before(entry.expires) {
		i.mu.Unlock()
		select {
		case <-ctx.Done():
			var zero T
			return zero, ctx.Err()
		case <-entry.done:
			return entry.items, entry.err
		}
	}
	if i.entries == nil {
		i.entries = make(map[catalogKey]*indexEntry[T])
	}
	if len(i.entries) >= 16 {
		var oldestKey catalogKey
		var oldest time.Time
		for candidate, entry := range i.entries {
			if oldest.IsZero() || entry.expires.Before(oldest) {
				oldestKey, oldest = candidate, entry.expires
			}
		}
		delete(i.entries, oldestKey)
	}
	entry := &indexEntry[T]{done: make(chan struct{}), expires: now.Add(time.Minute)}
	i.entries[key] = entry
	i.mu.Unlock()

	entry.items, entry.err = fetch(ctx, auth)
	i.mu.Lock()
	if entry.err != nil && i.entries[key] == entry {
		delete(i.entries, key)
	}
	close(entry.done)
	i.mu.Unlock()
	return entry.items, entry.err
}

func (i *accountCache[T]) clear() {
	i.mu.Lock()
	clear(i.entries)
	i.mu.Unlock()
}

func (c *Client) ClearCatalog() {
	c.artistsIndex.clear()
	c.tracksIndex.clear()
}
