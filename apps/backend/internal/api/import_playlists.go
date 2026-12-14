package api

import (
	"context"
	"slices"

	"roomtone/internal/model"
	"roomtone/internal/navidrome"
	"roomtone/internal/store"
)

func (m *importManager) applyPlaylistTargets(ctx context.Context) error {
	targets, err := m.db.PendingPlaylistTracks(ctx)
	if err != nil || len(targets) == 0 {
		return err
	}
	admins, err := m.db.ImportAdmins(ctx)
	if err != nil {
		return err
	}
	owners := make(map[string]navidrome.Credentials, len(admins))
	for _, a := range admins {
		owners[a.User.Name] = credentials(a)
	}
	for _, t := range targets {
		owner, ok := owners[t.Username]
		if !ok {
			continue
		}
		if err := m.applyPlaylistTarget(ctx, owner, t); err != nil {
			m.log.Warn("playlist import delayed", "error", err)
		}
	}
	return nil
}

func (m *importManager) applyPlaylistTarget(ctx context.Context, owner navidrome.Credentials, t store.ImportPlaylist) error {
	m.playlists.Lock()
	defer m.playlists.Unlock()
	p, err := m.engine.Playlist(ctx, owner, t.PlaylistID)
	if navidrome.IsCode(err, 70, 50) {
		return m.db.SetImportPlaylistStatus(ctx, t, "failed")
	}
	if err != nil {
		return err
	}
	if !p.Editable {
		return m.db.SetImportPlaylistStatus(ctx, t, "failed")
	}
	if !slices.ContainsFunc(p.Tracks, func(track model.Track) bool { return track.ID == t.TrackID }) {
		if len(p.Tracks) >= playlistCapacity {
			return m.db.SetImportPlaylistStatus(ctx, t, "failed")
		}
		if err := m.engine.AppendToPlaylist(ctx, owner, t.PlaylistID, []string{t.TrackID}); err != nil {
			return err
		}
	}
	return m.db.SetImportPlaylistStatus(ctx, t, "added")
}
