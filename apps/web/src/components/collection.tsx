import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Disc3, Heart, ListEnd, ListMusic, ListPlus, MoreHorizontal, Play, SkipForward } from 'lucide-react';
import { Fragment, useState } from 'react';
import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { api, describe } from '../api';
import type { Album, Artist, FavoriteKind, Playlist, Track } from '../api';
import { plural, timecode } from '../format';
import { useCurrentTrackID, usePlayer } from '../player/context';
import { useNotice } from './feedback';
import { Artwork, Button, Failure, IconButton, Loading, Modal, State } from './ui';
import { t } from '../i18n';

const entityLink = (collection: string, id: string) => `/${collection}/${encodeURIComponent(id)}`;

export const linkTo = {
  album: (id: string) => entityLink('albums', id),
  artist: (id: string) => entityLink('artists', id),
  playlist: (id: string) => entityLink('playlists', id),
};

export function ArtistLinks({ item, className }: { item: Pick<Track, 'artist' | 'artistId' | 'artists' | 'displayArtists'>; className?: string }) {
  const credits = item.displayArtists ?? (item.artists?.length ? item.artists : item.artistId ? [{ id: item.artistId, name: item.artist }] : []);
  return <span className={className}>{credits.length ? credits.map((credit, index) =>
    <Fragment key={`${credit.id}:${credit.name}:${index}`}>
      {index > 0 && ', '}
      {credit.id ? <Link to={linkTo.artist(credit.id)}>{credit.name}</Link> : credit.name}
    </Fragment>) : item.artist || t('common.unknownArtist')}</span>;
}

export function FavoriteButton({ kind, id, title, initial }: { kind: FavoriteKind; id: string; title: string; initial: boolean }) {
  const cache = useQueryClient();
  const notify = useNotice();
  const favorites = useQuery({ queryKey: ['favorites'], queryFn: ({ signal }) => api.favorites(signal), staleTime: 45_000 });
  const on = favorites.data ? favorites.data[kind].some((item) => item.id === id) : initial;
  const mutation = useMutation({
    mutationFn: (next: boolean) => api.favorite(kind, id, next),
    onSuccess: async () => {
      await cache.invalidateQueries({ queryKey: ['favorites'] });
    },
    onError: (error) => notify(describe(error), true),
  });
  const active = mutation.isPending ? mutation.variables ?? on : on;
  return <IconButton label={active ? t('collection.removeFavorite', { title }) : t('collection.addFavorite', { title })}
    aria-pressed={active} className={active ? 'is-on' : ''} disabled={mutation.isPending}
    onClick={() => mutation.mutate(!active)}>
    <Heart size={19} fill={active ? 'currentColor' : 'none'} />
  </IconButton>;
}

export function PlaySelection({ tracks }: { tracks?: Track[] }) {
  const player = usePlayer();
  const notify = useNotice();
  const play = useMutation({
    mutationFn: async () => tracks ?? api.playSelection(),
    onSuccess: (tracks) => {
      if (tracks.length) player.playTracks(tracks, 0, 'catalog');
      else notify(t('collection.noTracksToPlay'));
    },
    onError: (error) => notify(describe(error), true),
  });
  return <Button className="primary" disabled={play.isPending || tracks?.length === 0} onClick={() => play.mutate()}>
    <Play size={17} fill="currentColor" />{play.isPending ? t('collection.starting') : t('collection.playAllTracks')}
  </Button>;
}

function AlbumPlay({ album }: { album: Album }) {
  const mutate = usePlayAlbum();
  return <IconButton className="card-play" label={t('common.playTitle', { title: album.title })} disabled={mutate.isPending || album.trackCount === 0}
    onClick={() => mutate.mutate(album.id)}><Play size={17} fill="currentColor" /></IconButton>;
}

export function usePlayAlbum() {
  const player = usePlayer();
  const cache = useQueryClient();
  const notify = useNotice();
  return useMutation({
    mutationFn: (id: string) => cache.fetchQuery({ queryKey: ['album', id], queryFn: ({ signal }) => api.album(id, signal) }),
    onSuccess: (album) => {
      if (album.tracks.length) player.playTracks(album.tracks);
      else notify(t('collection.thisAlbumHasNoPlayableTracks'), true);
    },
    onError: (error) => notify(describe(error), true),
  });
}

export function AlbumGrid({ albums }: { albums: Album[] }) {
  return <div className="card-grid">{albums.map((a) => <article className="library-card" key={a.id}>
    <div className="card-image">
      <Link to={linkTo.album(a.id)} aria-label={t('collection.openTitle', { title: a.title })}><Artwork id={a.artworkId} url={a.artworkUrl} /></Link>
      <AlbumPlay album={a} />
    </div>
    <Link className="card-title ellipsis" to={linkTo.album(a.id)} title={a.title}>{a.title}</Link>
    <ArtistLinks item={a} className="card-meta ellipsis" />
  </article>)}</div>;
}

export function ArtistGrid({ artists }: { artists: Artist[] }) {
  return <div className="card-grid">{artists.map((a) => <article className="library-card artist-card" key={a.id}>
    <Link to={linkTo.artist(a.id)} aria-label={t('collection.openTitle', { title: a.name })}><Artwork id={a.artworkId} url={a.artworkUrl} className="circle" /></Link>
    <Link className="card-title ellipsis" to={linkTo.artist(a.id)} title={a.name}>{a.name}</Link>
    <p className="card-meta">{plural(a.trackCount ?? 0, 'track')}</p>
  </article>)}</div>;
}

export function PlaylistGrid({ playlists }: { playlists: Playlist[] }) {
  return <div className="card-grid">{playlists.map((p) => <article className="library-card" key={p.id}>
    <Link to={linkTo.playlist(p.id)} aria-label={t('collection.openTitle', { title: p.name })}><Artwork id={p.artworkId} /></Link>
    <Link className="card-title ellipsis" to={linkTo.playlist(p.id)} title={p.name}>{p.name}</Link>
    <p className="card-meta">{plural(p.trackCount, 'track')}{!p.editable && p.owner ? ` · ${p.owner}` : ''}</p>
  </article>)}</div>;
}

export type TrackOption = { label: string; action: () => void; destructive?: boolean };
type TrackListProps = {
  tracks: Track[];
  paged?: boolean;
  catalog?: boolean;
  numbered?: boolean;
  metadata?: (index: number) => ReactNode;
  options?: (index: number) => TrackOption[];
};

export function TrackRange({ start, size, total, onChange }: {
  start: number; size: number; total: number; onChange: (start: number) => void;
}) {
  if (total <= size) return null;
  return <label className="track-range">
    {t('collection.trackRange')}
    <select value={start} onChange={(event) => onChange(Number(event.target.value))}>
      {Array.from({ length: Math.ceil(total / size) }, (_, page) => {
        const from = page * size;
        return <option key={from} value={from}>{from + 1}–{Math.min(from + size, total)} / {total}</option>;
      })}
    </select>
  </label>;
}

export function TrackList({ tracks, paged, catalog, numbered, metadata, options }: TrackListProps) {
  const player = usePlayer();
  const active = useCurrentTrackID();
  const size = 120;
  const [visible, setVisible] = useState(size);
  const [start, setStart] = useState(0);
  const [menu, setMenu] = useState<number | null>(null);
  const selected = menu === null ? undefined : tracks[menu];
  if (tracks.length === 0) return <State title={t('collection.noTracksHere')} detail={t('collection.emptyCollectionDescription')} />;
  const first = paged ? Math.min(start, Math.floor((tracks.length - 1) / size) * size) : 0;
  const end = paged ? first + size : visible;
  return <>
    {paged && <TrackRange start={first} size={size} total={tracks.length} onChange={setStart} />}
    <ul className="track-list">
      {tracks.slice(first, end).map((track, offset) => {
        const index = first + offset;
        const play = () => player.playTracks(tracks, index, catalog ? 'catalog' : 'queue');
        return <li key={`${track.id}-${index}`} className={`track-row ${active === track.id ? 'track-current' : ''}`}>
        <IconButton className="row-play" label={t('common.playTitle', { title: track.title })} onClick={play}>
          {numbered ? <span className="track-number">{track.number || index + 1}</span> : <Artwork id={track.artworkId} url={track.artworkUrl} size={96} />}
          <Play className="row-play-icon" size={17} fill="currentColor" />
        </IconButton>
        <div className="track-info">
          <button className="track-title ellipsis" title={track.title} onClick={play}>{track.title}</button>
          <ArtistLinks item={track} className="track-artist ellipsis" />
        </div>
        <div className="track-context ellipsis">{metadata ? metadata(index)
          : track.albumId ? <Link to={linkTo.album(track.albumId)}>{track.album}</Link> : track.album}</div>
        <time className="track-duration" dateTime={`PT${Math.round(track.durationMs / 1000)}S`}>{timecode(track.durationMs)}</time>
        <FavoriteButton kind="tracks" id={track.id} title={track.title} initial={track.favorite} />
        <IconButton label={t('collection.trackActions', { title: track.title })} onClick={() => setMenu(index)}><MoreHorizontal size={20} /></IconButton>
      </li>;
      })}
    </ul>
    {!paged && visible < tracks.length && <Button className="load-more" onClick={() => setVisible(visible + size)}>{t('collection.showMoreTracks')}</Button>}
    {selected && menu !== null && <TrackMenu track={selected} options={options?.(menu)} onClose={() => setMenu(null)} />}
  </>;
}

export function TrackMenu({ track, onClose, options }: { track: Track; onClose: () => void; options?: TrackOption[] }) {
  const [choosing, setChoosing] = useState(false);
  const player = usePlayer();
  const notify = useNotice();
  const cache = useQueryClient();
  const playlists = useQuery({ queryKey: ['playlists'], queryFn: ({ signal }) => api.playlists(signal), enabled: choosing });
  const append = useMutation({
    mutationFn: (playlist: Playlist) => api.appendToPlaylist(playlist.id, { ids: [track.id] }),
    onSuccess: (_, item) => {
      void cache.invalidateQueries({ queryKey: ['playlists'] });
      void cache.invalidateQueries({ queryKey: ['playlist', item.id] });
      notify(t('playlists.addedTo', { name: item.name }));
      onClose();
    },
    onError: (error) => notify(describe(error), true),
  });
  const radio = useMutation({
    mutationFn: () => api.similar(track.id),
    onSuccess: (tracks) => {
      if (tracks.length) { player.playTracks([{ ...track, albumGainDb: undefined }, ...tracks], 0, 'similar'); onClose(); }
      else notify(t('collection.noOtherTracksInYourLibraryYet'));
    },
    onError: (error) => notify(describe(error), true),
  });
  const enqueue = (next: boolean) => {
    if (player.enqueue(track, next)) notify(next ? t('collection.playingNext') : t('collection.addedToTheQueue'));
    else notify(t('collection.theQueueIsFull'), true);
    onClose();
  };
  const editable = playlists.data?.filter((item) => item.editable) ?? [];
  return <Modal title={choosing ? t('collection.addToPlaylist') : track.title} onClose={onClose}>
    {choosing ? <div className="menu-actions">
      {playlists.isPending ? <Loading /> : playlists.error
        ? <Failure error={playlists.error} retry={() => { void playlists.refetch(); }} />
        : editable.length === 0 ? <State title={t('collection.noEditablePlaylists')} detail={t('collection.createPlaylistFirst')} icon={<ListMusic size={21} />} />
          : editable.map((item) => <Button disabled={append.isPending} key={item.id} onClick={() => append.mutate(item)}>
            <ListMusic size={18} />{item.name}
          </Button>)}
      <Button className="text-button" onClick={() => setChoosing(false)}>{t('collection.backToTrackActions')}</Button>
    </div> : <div className="menu-actions">
      <Button disabled={radio.isPending} onClick={() => radio.mutate()}><Play size={18} />{t('collection.playWithSimilarTracks')}</Button>
      <Button onClick={() => enqueue(true)}><SkipForward size={18} />{t('collection.playNext')}</Button>
      <Button onClick={() => enqueue(false)}><ListEnd size={18} />{t('collection.addToQueue')}</Button>
      <Button onClick={() => setChoosing(true)}><ListPlus size={18} />{t('collection.addToPlaylist')}</Button>
      {track.albumId && <Link className="button" to={linkTo.album(track.albumId)} onClick={onClose}><Disc3 size={18} />{t('common.viewAlbum')}</Link>}
      {options?.map((option) => <Button key={option.label} className={option.destructive ? 'danger-text' : ''} onClick={() => {
        option.action();
        onClose();
      }}>{option.label}</Button>)}
    </div>}
  </Modal>;
}
