import { useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Check, ListMusic, Plus, Search } from 'lucide-react';
import { api, describe, type PlaylistDetail } from '../api';
import { plural, timecode } from '../format';
import { t } from '../i18n';
import { useNotice } from './feedback';
import { Artwork, Button, Failure, Loading, Modal } from './ui';

export function AddPlaylistTracks({ playlist }: { playlist: PlaylistDetail }) {
  const [open, setOpen] = useState(false);
  return <><Button onClick={() => setOpen(true)}><Plus size={16} />{t('playlists.addTracks')}</Button>
    {open && <TrackPicker playlist={playlist} close={() => setOpen(false)} />}</>;
}

function TrackPicker({ playlist, close }: { playlist: PlaylistDetail; close: () => void }) {
  const [text, search] = useState('');
  const [limit, setLimit] = useState(60);
  const [selected, select] = useState(new Set<string>());
  const [review, setReview] = useState(false);
  const query = useQuery({ queryKey: ['playlist-candidates'], queryFn: () => api.playSelection() });
  const cache = useQueryClient();
  const notify = useNotice();
  const existing = useMemo(() => new Set(playlist.tracks.map((t) => t.id)), [playlist.tracks]);
  const additions = [...selected].filter(id => !existing.has(id));
  const exceedsCapacity = playlist.tracks.length + additions.length > 10000;
  const save = useMutation({
    mutationFn: () => api.setPlaylistOrder(playlist.id, {revision: playlist.revision, ids: [...playlist.tracks.map(t => t.id), ...additions]}),
    onError: () => cache.invalidateQueries({queryKey: ['playlist', playlist.id]}),
    onSuccess: (updated) => {
      cache.setQueryData(['playlist', playlist.id], updated);
      void cache.invalidateQueries({queryKey: ['playlists']});
      notify(t('playlists.addedTo', { name: playlist.name }));
      close();
    },
  });
  const candidates = useMemo(() => (query.data ?? []).filter(track => !existing.has(track.id)), [query.data, existing]);
  const matches = useMemo(() => {
    const terms = text.trim().toLocaleLowerCase().split(/\s+/);
    return candidates.filter(track => {
      const fields = [track.title, track.artist, track.album].join(' ').toLocaleLowerCase();
      return terms.every(term => fields.includes(term));
    });
  }, [text, candidates]);
  const byId = useMemo(() => new Map(candidates.map(track => [track.id, track])), [candidates]);
  const shown = review ? additions.flatMap(id => byId.get(id) ?? []) : matches;
  const allSelected = matches.length > 0 && matches.every(track => selected.has(track.id));
  function toggleMatches() {
    const next = new Set(selected);
    for (const track of matches) {
      if (allSelected) next.delete(track.id);
      else next.add(track.id);
    }
    select(next);
  }
  function toggle(trackId: string) {
    const next = new Set(selected);
    if (!next.delete(trackId)) next.add(trackId);
    select(next);
  }
  function changeView(next: boolean) {
    setReview(next);
    setLimit(60);
  }
  return <Modal title={t('playlists.addTracksToPlaylist')} className="playlist-picker" onClose={() => { if (!save.isPending) close(); }}>
    <p className="picker-destination"><ListMusic size={17} aria-hidden="true" /><strong>{playlist.name}</strong><span>· {plural(playlist.tracks.length, 'track')}</span></p>
    <div className="picker-controls">
      <div className="picker-tabs" role="group" aria-label={t('playlists.tracksToShow')}>
        <button type="button" aria-pressed={!review} onClick={() => changeView(false)}>{t('common.library')}</button>
        <button type="button" aria-pressed={review} onClick={() => changeView(true)}>{t('playlists.selected')} <span>{additions.length}</span></button>
      </div>
      {!review && <label className="picker-search"><Search size={18} aria-hidden="true" />
        <input type="search" aria-label={t('playlists.findTracks')} placeholder={t('playlists.titleArtistOrAlbum')}
          value={text} onChange={(e) => { search(e.target.value); setLimit(60); }} /></label>}
    </div>
    {!query.isPending && !query.error && <div className="picker-bulk">
      <span>{plural(shown.length, 'track')}</span>
      {review ? <button type="button" disabled={!additions.length || save.isPending} onClick={() => select(new Set())}>{t('playlists.clearSelection')}</button>
        : <button type="button" disabled={!matches.length || save.isPending} onClick={toggleMatches}>
          {allSelected ? t('playlists.clearMatches') : t('playlists.selectAllMatches')}</button>}
    </div>}
    <div className="picker-results" key={review ? 'selected' : text}>
      {query.isPending ? <Loading /> : query.error ? <Failure error={query.error} retry={() => { void query.refetch(); }} /> : shown.length === 0 ?
        <p className="picker-empty">{review ? t('playlists.noTracksSelectedYet') : !query.data?.length ? t('common.yourLibraryIsEmpty') :
          !candidates.length ? t('playlists.allLibraryTracksAreAlreadyInThis') : t('playlists.noMatches')}</p> : <>
        {shown.slice(0, limit).map(track => <label key={track.id} className="picker-track">
          <input type="checkbox" checked={selected.has(track.id)} disabled={save.isPending} onChange={() => toggle(track.id)} />
          <Artwork id={track.artworkId} url={track.artworkUrl} size={96} />
          <span className="picker-track-copy"><strong>{track.title}</strong><small>{[track.artist, track.album].filter(Boolean).join(' · ')}</small></span>
          <span className="picker-duration">{timecode(track.durationMs)}</span>
        </label>)}
        {shown.length > limit && <Button className="picker-more" onClick={() => setLimit(limit + 60)}>{t('playlists.showMore')}</Button>}
      </>}
    </div>
    {exceedsCapacity && <p className="form-error" role="alert">{t('playlists.aPlaylistCanHoldUpTo10')}</p>}
    {save.error && <p className="form-error" role="alert">{describe(save.error)}</p>}
    <footer className="picker-footer"><Button disabled={save.isPending} onClick={close}>{t('common.cancel')}</Button>
      <Button className="primary" disabled={!additions.length || exceedsCapacity || save.isPending} onClick={() => save.mutate()}>
        <Check size={17} aria-hidden="true" />{save.isPending ? t('playlists.adding') : t('playlists.addSelected')} ({additions.length})
      </Button></footer>
  </Modal>;
}
