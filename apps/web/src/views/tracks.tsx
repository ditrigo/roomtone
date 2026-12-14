import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Music2, Pencil, Play } from 'lucide-react';
import { useState } from 'react';
import { Link, useParams, useSearchParams } from 'react-router-dom';
import { api, describe } from '../api';
import type { Schema, Track, TrackFilter, TrackSort } from '../api';
import { ArtistLinks, linkTo, TrackList } from '../components/collection';
import { DeleteTrack, MetadataControls } from '../components/catalog-admin';
import { CatalogHero, releaseDate } from '../components/catalog-detail';
import { useNotice } from '../components/feedback';
import { Button, Failure, IconButton, Loading, Modal, PageTitle, Section, State } from '../components/ui';
import { timecode } from '../format';
import { t } from '../i18n';
import { usePlayer } from '../player/context';
import { LibraryTabs, More } from './library';

const sortLabels = {
  title: 'tracks.trackTitle',
  artist: 'common.artist',
  album: 'common.album',
  year: 'tracks.releaseYear',
} as const satisfies Record<TrackSort, string>;

function nextPage<T>(last: { hasMore: boolean }, pages: { items: T[] }[]) {
  return last.hasMore ? pages.reduce((offset, page) => offset + page.items.length, 0) : undefined;
}

function TrackResults({ tracks, admin }: { tracks: Track[]; admin: boolean }) {
  const [selected, setSelected] = useState<Track | null>(null);
  return <>
    <TrackList tracks={tracks} options={admin ? (index) => [{
      label: t('tracks.editMetadataAndCover'),
      action: () => { const track = tracks[index]; if (track) setSelected(track); },
    }] : undefined} />
    {selected && <TrackEditor track={selected} onClose={() => setSelected(null)} />}
  </>;
}

export function TracksView({ admin }: { admin: boolean }) {
  const [params, setParams] = useSearchParams();
  const sort = params.get('sort') ?? 'title';
  const filter: TrackFilter = {
    sort: Object.hasOwn(sortLabels, sort) ? sort as TrackSort : 'title',
    genre: params.get('genre') ?? '',
    year: params.get('year') ?? '',
  };
  const page = useInfiniteQuery({
    queryKey: ['tracks', filter], initialPageParam: 0,
    queryFn: ({ pageParam, signal }) => api.tracks(filter, pageParam, signal),
    getNextPageParam: (last, pages) => nextPage(last, pages),
  });
  const facets = page.data?.pages[0]?.filters;
  const tracks = page.data?.pages.flatMap((p) => p.items) ?? [];
  function change(key: keyof TrackFilter, value: string) {
    const next = new URLSearchParams(params);
    if (value) next.set(key, value);
    else next.delete(key);
    setParams(next, { replace: true });
  }
  return <>
    <PageTitle title={t('common.allTracks')} action={<Link className="button" to="/duplicates">
      {t('tracks.findDuplicates')}
    </Link>} />
    <LibraryTabs />
    <div className="catalog-filters">
      <label className="select-label">{t('common.sortBy')}
        <select value={filter.sort} onChange={(event) => change('sort', event.target.value)}>
          {Object.entries(sortLabels).map(([id, label]) => <option key={id} value={id}>{t(label)}</option>)}
        </select>
      </label>
      <label className="select-label">{t('common.genre')}
        <select value={filter.genre} onChange={(event) => change('genre', event.target.value)}>
          <option value="">{t('tracks.allGenres')}</option>
          {filter.genre && !facets?.genres.includes(filter.genre) && <option>{filter.genre}</option>}
          {facets?.genres.map((value) => <option key={value}>{value}</option>)}
        </select>
      </label>
      <label className="select-label">{t('tracks.year')}
        <select value={filter.year} onChange={(event) => change('year', event.target.value)}>
          <option value="">{t('tracks.allYears')}</option>
          {filter.year && !facets?.years.includes(Number(filter.year)) && <option>{filter.year}</option>}
          {facets?.years.map((value) => <option key={value}>{value}</option>)}
        </select>
      </label>
    </div>
    {page.isPending ? <Loading /> : page.error && !page.data ? <Failure error={page.error} retry={() => { void page.refetch(); }} />
      : tracks.length ? <TrackResults key={params.toString()} tracks={tracks} admin={admin} />
        : <State title={t('tracks.noMatchingTracks')} />}
    <More query={page} label={t('tracks.loadMoreTracks')} />
  </>;
}

export function RecentTracksView({ admin }: { admin: boolean }) {
  const page = useInfiniteQuery({
    queryKey: ['recent-import-tracks'], initialPageParam: 0,
    queryFn: ({ pageParam, signal }) => api.recentImports(pageParam, signal),
    getNextPageParam: (last, pages) => nextPage(last, pages),
  });
  const tracks = page.data?.pages.flatMap((p) => p.items) ?? [];
  return <>
    <PageTitle title={t('common.recentlyUploaded')} action={admin &&
      <Link to="/imports" className="button">{t('tracks.importResults')}</Link>} />
    <LibraryTabs />
    {page.isPending ? <Loading /> : page.error && !page.data ? <Failure error={page.error} retry={() => { void page.refetch(); }} />
      : tracks.length ? <TrackResults tracks={tracks} admin={admin} />
        : <State title={t('tracks.noUploadedTracksYet')}
          detail={t('tracks.recentUploadsDescription')} />}
    <More query={page} label={t('tracks.loadMoreTracks')} />
  </>;
}

export function DuplicatesView({ admin }: { admin: boolean }) {
  const page = useInfiniteQuery({
    queryKey: ['duplicates'], initialPageParam: 0,
    queryFn: ({ pageParam, signal }) => api.duplicates(pageParam, signal),
    getNextPageParam: (last, pages) => nextPage(last, pages),
  });
  const groups = page.data?.pages.flatMap((p) => p.items) ?? [];
  return <>
    <PageTitle title={t('tracks.possibleDuplicates')}
      description={t('tracks.duplicatesDescription')}
      action={<Link to="/tracks" className="button">{t('common.allTracks')}</Link>} />
    {page.isPending ? <Loading /> : page.error && !page.data ? <Failure error={page.error} retry={() => { void page.refetch(); }} />
      : groups.length ? groups.map(({ tracks }) => <Section key={tracks[0]?.id} title={tracks[0]?.title || t('tracks.matchingTracks')}>
        <TrackResults tracks={tracks} admin={admin} />
      </Section>) : <State title={t('tracks.noPossibleDuplicatesFound')} />}
    <More query={page} label={t('tracks.loadMoreMatches')} />
  </>;
}

export function TrackView({ admin }: { admin: boolean }) {
  const { id = '' } = useParams();
  const player = usePlayer();
  const query = useQuery({ queryKey: ['track', id], queryFn: ({ signal }) => api.track(id, signal) });
  const [editing, setEditing] = useState(false);
  if (query.isPending) return <Loading />;
  if (!query.data) return <Failure error={query.error} retry={() => { void query.refetch(); }} />;
  const track = query.data;
  const source = track.sourceMetadata;
  const date = source?.date?.slice(0, 4) === String(track.year) ? source?.date : undefined;
  const number = source?.trackNumber || track.number;
  const disc = source?.discNumber || track.disc;
  return <>
    <CatalogHero kind="track" icon={<Music2 size={15} />} title={track.title} item={track}
      summary={<div className="detail-byline"><ArtistLinks item={track} />
        {track.album && (track.albumId ? <Link to={linkTo.album(track.albumId)}>{track.album}</Link> : <span>{track.album}</span>)}</div>}
      facts={[
        [t('common.released'), releaseDate(date, track.year)],
        [t('common.genre'), track.genre],
        [t('tracks.duration'), track.durationMs > 0 && timecode(track.durationMs)],
        [t('tracks.trackNo'), number > 0 && number],
        [t('tracks.disc'), disc > 0 && disc],
        ['ISRC', source?.isrc],
      ]}
      actions={<Button className="primary" onClick={() => player.playTracks([track])}>
        <Play size={17} fill="currentColor" />{t('common.play')}
      </Button>}
      adminActions={admin && <>
        <MetadataControls kind="track" id={track.id} label={track.title}
          artist={source?.artist || track.artists?.[0]?.name || track.artist} value={source} />
        <IconButton label={t('tracks.editMetadataAndCover')} onClick={() => setEditing(true)}><Pencil size={17} /></IconButton>
        <DeleteTrack id={track.id} title={track.title} />
      </>} />
    {editing && <TrackEditor track={track} onClose={() => setEditing(false)} />}
  </>;
}

function TrackEditor({ track, onClose }: { track: Track; onClose: () => void }) {
  const cache = useQueryClient();
  const notice = useNotice();
  const [values, setValues] = useState({ title: track.title, artist: track.artist, album: track.album, genre: track.genre ?? '', year: String(track.year || '') });
  const label = {
    title: t('common.title'), artist: t('common.artist'), album: t('common.album'),
    genre: t('common.genre'), year: t('tracks.year'),
  };
  const edit = useMutation({
    mutationFn: (command: { metadata: Schema<'TrackMetadata'> } | { file: File } | 'reset-tags' | 'reset-image') => {
      if (command === 'reset-tags') return api.clearTrackMetadata(track.id);
      if (command === 'reset-image') return api.clearTrackArtwork(track.id);
      return 'file' in command ? api.saveTrackArtwork(track.id, command.file) : api.saveTrackMetadata(track.id, command.metadata);
    },
    onSuccess: async () => {
      await cache.invalidateQueries({ predicate: (query) => ['tracks', 'album', 'track', 'home', 'favorites', 'search', 'playlist', 'recent-import-tracks', 'duplicates'].includes(String(query.queryKey[0])) });
      notice(t('tracks.trackUpdated'));
      onClose();
    },
  });
  return <Modal title={t('tracks.editMetadataAndCover')} onClose={onClose}>
    <p className="muted">{t('tracks.editTagsDescription')}</p>
    <form className="dialog-form" onSubmit={(event) => {
      event.preventDefault();
      edit.mutate({ metadata: { ...values, year: Number(values.year || 0) } });
    }}>
      {(['title', 'artist', 'album', 'genre', 'year'] as const).map((field) => <label key={field}>
        {label[field]}
        <input value={values[field]} required={field === 'title' || field === 'artist' || field === 'album'}
          type={field === 'year' ? 'number' : 'text'} min={0} max={9999} maxLength={240}
          onChange={(event) => setValues((old) => ({ ...old, [field]: event.target.value }))} />
      </label>)}
      <div className="form-actions">
        <Button onClick={() => edit.mutate('reset-tags')} disabled={edit.isPending}>{t('tracks.restoreOriginalTags')}</Button>
        <Button className="primary" type="submit" disabled={edit.isPending}>{t('tracks.saveTags')}</Button>
      </div>
    </form>
    <div className="dialog-form cover-editor">
      <label>{t('tracks.replaceCoverPngOrJpeg')}
        <input type="file" accept="image/png,image/jpeg" disabled={edit.isPending} onChange={(event) => {
          const file = event.target.files?.[0];
          if (file) edit.mutate({ file });
        }} />
      </label>
      {track.artworkId.startsWith('rtcover-') && <Button onClick={() => edit.mutate('reset-image')} disabled={edit.isPending}>
        {t('tracks.restoreOriginalCover')}
      </Button>}
      {edit.error && <p className="form-error" role="alert">{describe(edit.error)}</p>}
    </div>
  </Modal>;
}
