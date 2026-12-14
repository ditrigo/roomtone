import { AddPlaylistTracks } from '../components/playlist-picker';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ListMusic, Pencil, Play, Plus, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { api, describe } from '../api';
import type { PlaylistDetail } from '../api';
import { linkTo, PlaylistGrid, TrackList } from '../components/collection';
import type { TrackOption } from '../components/collection';
import { useNotice } from '../components/feedback';
import { Artwork, Button, Failure, IconButton, Loading, Modal, PageTitle, Section, State } from '../components/ui';
import { plural, timeLabel } from '../format';
import { t } from '../i18n';
import { usePlayer } from '../player/context';
import { LibraryTabs } from './library';

export function PlaylistForm({ item, onClose }: { item?: PlaylistDetail; onClose: () => void }) {
  const [name, setName] = useState(item?.name ?? '');
  const cache = useQueryClient();
  const navigate = useNavigate();
  const notify = useNotice();
  const mutation = useMutation({
    mutationFn: () => item ? api.renamePlaylist(item.id, { name: name.trim() }) : api.createPlaylist({ name: name.trim() }),
    onSuccess: (saved) => {
      cache.setQueryData(['playlist', saved.id], saved);
      void cache.invalidateQueries({ queryKey: ['playlists'] });
      notify(item ? t('playlists.playlistRenamed') : t('playlists.playlistCreated'));
      onClose();
      if (!item) void navigate(linkTo.playlist(saved.id));
    },
  });
  return <Modal title={item ? t('playlists.renamePlaylist') : t('common.newPlaylist')} onClose={onClose}>
    <form className="dialog-form" onSubmit={(event) => {
      event.preventDefault();
      if (name.trim()) mutation.mutate();
    }}>
      <label htmlFor="playlist-name">{t('common.playlistName')}</label>
      <input id="playlist-name" required value={name} maxLength={120} autoFocus onChange={(event) => setName(event.target.value)} placeholder={t('playlists.giveItAName')} />
      {mutation.error && <p className="form-error" role="alert">{describe(mutation.error)}</p>}
      <div className="form-actions"><Button onClick={onClose}>{t('common.cancel')}</Button>
        <Button type="submit" className="primary" disabled={!name.trim() || mutation.isPending}>
          {item ? t('playlists.saveName') : t('playlists.createPlaylist')}
        </Button></div>
    </form>
  </Modal>;
}

export function PlaylistsView({ onCreate }: { onCreate: () => void }) {
  const query = useQuery({ queryKey: ['playlists'], queryFn: ({ signal }) => api.playlists(signal) });
  return <>
    <PageTitle title={t('common.playlists')} action={<Button className="primary" onClick={onCreate}><Plus size={18} />{t('common.newPlaylist')}</Button>} />
    <LibraryTabs />
    {query.isPending ? <Loading cards /> : query.error && !query.data ? <Failure error={query.error} retry={() => { void query.refetch(); }} />
      : query.data?.length ? <PlaylistGrid playlists={query.data} /> : <State title={t('playlists.makeYourFirstPlaylist')}
        detail={t('playlists.createAPlaylistThenAddTracksFrom')}
        icon={<ListMusic size={23} />} action={<Button onClick={onCreate}>{t('common.newPlaylist')}</Button>} />}
  </>;
}

export function PlaylistView() {
  const { id = '' } = useParams();
  const player = usePlayer();
  const query = useQuery({ queryKey: ['playlist', id], queryFn: ({ signal }) => api.playlist(id, signal) });
  const cache = useQueryClient();
  const navigate = useNavigate();
  const notify = useNotice();
  const [dialog, setDialog] = useState<'rename' | 'delete' | null>(null);
  const edit = useMutation({
    mutationFn: ({ ids, revision }: { ids: string[]; revision: string }) => api.setPlaylistOrder(id, { ids, revision }),
    onSuccess: (item) => {
      cache.setQueryData(['playlist', id], item);
      void cache.invalidateQueries({ queryKey: ['playlists'] });
    },
    onError: (error) => {
      notify(describe(error), true);
      void query.refetch();
    },
  });
  const remove = useMutation({
    mutationFn: () => api.deletePlaylist(id),
    onSuccess: () => {
      setDialog(null);
      cache.removeQueries({ queryKey: ['playlist', id] });
      void cache.invalidateQueries({ queryKey: ['playlists'] });
      notify(t('playlists.playlistDeleted'));
      void navigate('/playlists', { replace: true });
    },
  });
  if (query.isPending) return <Loading />;
  if (query.error && !query.data) return <Failure error={query.error} retry={() => { void query.refetch(); }} />;
  const item = query.data;
  if (!item) return null;
  const options = item.editable ? (index: number): TrackOption[] => {
    if (edit.isPending) return [];
    const ids = item.tracks.map((track) => track.id);
    const move = (to: number) => {
      const next = [...ids];
      const [moved] = next.splice(index, 1);
      if (moved) {
        next.splice(to, 0, moved);
        edit.mutate({ ids: next, revision: item.revision });
      }
    };
    return [
      ...(index > 0 ? [{ label: t('playlists.moveUpInPlaylist'), action: () => move(index - 1) }] : []),
      ...(index < item.tracks.length - 1 ? [{ label: t('playlists.moveDownInPlaylist'), action: () => move(index + 1) }] : []),
      { label: t('playlists.removeFromPlaylist'), destructive: true, action: () => edit.mutate({ ids: ids.filter((_, i) => i !== index), revision: item.revision }) },
    ];
  } : undefined;
  return <>
    <div className="detail-hero">
      <Artwork id={item.artworkId} size={640} eager />
      <div className="detail-info">
        <p className="eyebrow"><ListMusic size={16} /> {t('playlists.playlist')}</p>
        <h1>{item.name}</h1>
        <p className="detail-meta">{[item.owner, plural(item.tracks.length, 'track'), timeLabel(item.durationMs)].filter(Boolean).join(' · ')}</p>
        <div className="detail-actions">
          <Button className="primary" disabled={!item.tracks.length} onClick={() => player.playTracks(item.tracks)}>
            <Play size={17} fill="currentColor" />{t('playlists.playPlaylist')}
          </Button>
          {item.editable && <>
            <AddPlaylistTracks playlist={item} />
            <IconButton label={t('playlists.renamePlaylist')} onClick={() => setDialog('rename')}><Pencil size={18} /></IconButton>
            <IconButton label={t('playlists.deletePlaylist')} onClick={() => setDialog('delete')}><Trash2 size={18} /></IconButton>
          </>}
        </div>
      </div>
    </div>
    <Section title={t('common.tracks')}>
      {item.tracks.length ? <TrackList key={id} tracks={item.tracks} options={options} paged />
        : <State title={t('playlists.thisPlaylistIsEmpty')}
          detail={t('playlists.chooseAddTracksToFillThisPlaylist')} />}
    </Section>
    {dialog === 'rename' && <PlaylistForm item={item} onClose={() => setDialog(null)} />}
    {dialog === 'delete' && <Modal title={t('playlists.deletePlaylistTitle')} onClose={() => setDialog(null)}>
      <p className="muted">{t('playlists.removeConfirmation', { name: item.name })}</p>
      {remove.error && <p className="form-error" role="alert">{describe(remove.error)}</p>}
      <div className="form-actions">
        <Button onClick={() => setDialog(null)}>{t('common.cancel')}</Button>
        <Button className="danger" disabled={remove.isPending} onClick={() => remove.mutate()}>{t('playlists.deletePlaylist')}</Button>
      </div>
    </Modal>}
  </>;
}
