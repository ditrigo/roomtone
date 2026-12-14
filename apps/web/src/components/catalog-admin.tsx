import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Database, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { api, describe, type Schema } from '../api';
import { timecode } from '../format';
import { t } from '../i18n';
import { useServerInfo } from '../server-info';
import { Button, IconButton, Modal } from './ui';

const catalogKeys = new Set(['album', 'albums', 'artist', 'artists', 'track', 'tracks', 'favorites',
  'search', 'home', 'artist-discovery', 'playlist', 'playlists', 'recent-import-tracks', 'duplicates']);

type SourceMetadata = Schema<'SourceMetadata'>;

function metadataSummary(value: SourceMetadata) {
  const artists = value.contributors?.map((artist) => artist.name).join(', ') || value.artist;
  return [artists, value.album, value.date, value.durationMs ? timecode(value.durationMs) : undefined,
    value.genre, value.country, value.type, value.comment].filter(Boolean).join(' · ');
}

export function MetadataControls({ kind, id, label, artist, value }: {
  kind: Schema<'MetadataKind'>; id: string; label: string; artist?: string; value?: SourceMetadata;
}) {
  const [open, setOpen] = useState(false);
  const provider = useServerInfo().data?.metadataProvider;
  if (!provider && !value) return null;
  return <>
    <Button className="metadata-trigger" onClick={() => setOpen(true)}><Database aria-hidden="true" size={16} />{t(provider ? 'catalog.findMetadata' : 'catalog.removeSavedMetadata')}</Button>
    {open && <MetadataDialog kind={kind} id={id} label={label} initialArtist={artist} value={value} provider={provider} close={() => setOpen(false)} />}
  </>;
}

function MetadataDialog({ kind, id, label, initialArtist, value, provider, close }: {
  kind: Schema<'MetadataKind'>; id: string; label: string; initialArtist?: string; value?: SourceMetadata; provider?: string; close: () => void;
}) {
  const [query, setQuery] = useState(label);
  const [artist, setArtist] = useState(initialArtist ?? '');
  const savedID = provider && value?.provider === provider ? value.id : undefined;
  const [selected, setSelected] = useState(savedID ?? '');
  const cache = useQueryClient();
  const search = useMutation({
    mutationFn: ({ term, performer }: { term: string; performer: string }) => api.findMetadata(kind, term, performer),
  });
  const preview = useQuery({
    queryKey: ['metadata-preview', provider, kind, selected],
    queryFn: ({ signal }) => api.previewMetadata(kind, selected, signal),
    enabled: Boolean(selected),
    retry: false,
    staleTime: 60_000,
  });
  const save = useMutation({
    mutationFn: (externalID: string | null) => api.saveSourceMetadata(kind, id, externalID),
    onSuccess: async () => {
      await cache.invalidateQueries({ predicate: (entry) => catalogKeys.has(String(entry.queryKey[0])) });
      close();
    },
  });
  return <Modal title={t(provider ? 'catalog.findExternalMetadata' : 'catalog.removeSavedMetadata')} onClose={close}>
    {provider && <>
    <form className="metadata-search" onSubmit={(event) => {
      event.preventDefault();
      setSelected('');
      save.reset();
      search.mutate({ term: query.trim(), performer: artist.trim() });
    }}>
      <div className="metadata-fields">
        <label>{kind === 'artist' ? t('catalog.artistName') : t('common.title')}
          <input value={query} onChange={(event) => setQuery(event.target.value)} maxLength={200} required />
        </label>
        {kind !== 'artist' && <label>{t('catalog.artistOptional')}
          <input value={artist} onChange={(event) => setArtist(event.target.value)} maxLength={200} />
        </label>}
      </div>
      <Button type="submit" disabled={!query.trim() || search.isPending || save.isPending}>
        {search.isPending ? t('catalog.searching') : t('catalog.search')}
      </Button>
    </form>
    {search.error && <p role="alert">{describe(search.error)}</p>}
    {search.isSuccess && search.data.length === 0 && <p>{t('catalog.noMatchesFound')}</p>}
    {search.data && search.data.length > 0 && <div className="metadata-options">
      {search.data.map((item) => <button key={item.id} type="button" aria-pressed={selected === item.id}
        disabled={save.isPending} onClick={() => { save.reset(); setSelected(item.id); }}>
        {item.imageUrl && <img className="metadata-artwork" alt="" src={item.imageUrl} loading="lazy" />}
        <div>
          <strong>{item.title}</strong>
          <span>{metadataSummary(item)}</span>
        </div>
      </button>)}
    </div>}
    {selected && preview.isPending && <p role="status">{t('catalog.loadingRecordDetails')}</p>}
    {preview.error && <div className="metadata-preview" role="alert">
      <span>{describe(preview.error)}</span>
      <Button disabled={preview.isFetching} onClick={() => { void preview.refetch(); }}>{t('common.tryAgain')}</Button>
    </div>}
    {preview.data && <div className="metadata-preview" aria-live="polite">
      <strong>{preview.data.title}</strong>
      <span>{[metadataSummary(preview.data), preview.data.isrc].filter(Boolean).join(' · ')}</span>
    </div>}
    </>}
    {save.error && <p role="alert">{describe(save.error)}</p>}
    <div className="form-actions">
      {value && <Button disabled={save.isPending} onClick={() => save.mutate(null)}>{t('catalog.removeSavedMetadata')}</Button>}
      {provider && <Button className="primary" disabled={!preview.data || preview.isError || save.isPending || search.isPending}
        onClick={() => save.mutate(selected)}>{savedID === selected ? t('catalog.updateFromSource')
          : t('catalog.applySelectedMetadata')}</Button>}
    </div>
  </Modal>;
}

export function DeleteTrack({ id, title }: { id: string; title: string }) {
  const [open, setOpen] = useState(false);
  const navigate = useNavigate();
  const cache = useQueryClient();
  const remove = useMutation({
    mutationFn: () => api.deleteTrack(id),
    onSuccess: () => {
      void cache.invalidateQueries({ predicate: (entry) => catalogKeys.has(String(entry.queryKey[0])) });
      void navigate('/tracks', { replace: true });
    },
  });
  return <>
    <IconButton className="detail-delete" label={t('catalog.deleteTrack')} onClick={() => setOpen(true)}><Trash2 size={17} /></IconButton>
    {open && <Modal title={t('catalog.deleteTrackTitle')} onClose={() => setOpen(false)}>
      <p className="muted">{t('catalog.removeTrackConfirmation', { title })}</p>
      {remove.error && <p role="alert">{describe(remove.error)}</p>}
      <div className="form-actions">
        <Button onClick={() => setOpen(false)} disabled={remove.isPending}>{t('common.cancel')}</Button>
        <Button className="danger" disabled={remove.isPending} onClick={() => remove.mutate()}>{t('catalog.deleteTrack')}</Button>
      </div>
    </Modal>}
  </>;
}
