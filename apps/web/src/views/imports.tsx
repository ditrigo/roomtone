import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ChevronRight, FileAudio2, ListMusic, Upload } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { api, ApiError, describe } from '../api';
import type { Schema } from '../api';
import { TrackList } from '../components/collection';
import { Button, Failure, Loading, PageTitle, Section, State } from '../components/ui';
import { calendar, formatNumber } from '../format';
import { t } from '../i18n';

type Result = Schema<'ImportResult'>;
type UploadFile = { key: string; file: File; playlistId?: string; state: 'waiting' | 'sending' | 'failed' | 'saved'; error?: string; result?: Result };

function importError(error: unknown) {
  const errors: Record<string, string> = {
    unsupported_audio: t('imports.unsupportedAudioFormat'),
    invalid_audio: t('imports.theFileIsEmptyOrDamaged'),
    storage_full: t('imports.theServerIsOutOfDiskSpace'),
    import_busy: t('imports.theServerIsBusyRetryThisFile'),
    body_too_large: t('imports.theFileExceeds1Gib'),
    import_unavailable: t('imports.storageUnavailable'),
    import_library_unavailable: t('imports.libraryNotInitialized'),
    upload_interrupted: t('imports.uploadInterruptedRetryThisFile'),
    network: t('imports.networkInterrupted'),
  };
  return error instanceof ApiError ? errors[error.code] ?? describe(error) : describe(error);
}

const addLabel = () => t('imports.addMusic');
export function AddMusicLink({ compact = false }: { compact?: boolean }) {
  return <Link className={compact ? 'button header-upload' : 'button primary'} aria-label={addLabel()} title={addLabel()} to="/imports">
    <Upload size={18} /><span>{addLabel()}</span>
  </Link>;
}

function ResultStatus({ item }: {item: Result}) {
  if (item.status === 'ready') return <Link className="text-link" to={`/imports/${item.id}`}>{t('imports.openTrack')}<ChevronRight size={15} aria-hidden="true" /></Link>;
  if (item.errorCode === 'index_unavailable') return <span>{t('imports.savedWaitingForEngine')}</span>;
  if (item.status === 'index_error') return <span>{t('imports.theScannerCouldNotFindThisOriginal')}</span>;
  return <span>{t('imports.savedOnTheServerWaitingForThe')}</span>;
}

function SelectedResult({ saved, current, playlistId }: { saved: Result; current?: Result; playlistId?: string }) {
  const missingFromPage = !current && saved.status === 'indexing';
  const query = useQuery({
    queryKey: ['import', saved.id, playlistId], enabled: !!playlistId || missingFromPage,
    queryFn: ({ signal }) => api.importResult(saved.id, signal, playlistId),
    refetchInterval: (entry) => entry.state.data?.status === 'indexing' || entry.state.data?.playlistStatus === 'pending' ? 2500 : false,
  });
  const item = query.data ?? current ?? saved;
  return <><ResultStatus item={item} />{playlistId && <small>{item.playlistStatus === 'added' ? t('imports.addedToPlaylist') : item.playlistStatus === 'failed' ? t('imports.playlistUnavailableOrFull') : t('imports.waitingToAddToPlaylist')}</small>}</>;
}

export function ImportsView({ account }: { account: string }) {
  const [files, setFiles] = useState<UploadFile[]>([]);
  const [target, setTarget] = useState('');
  const [createdPlaylist, setCreatedPlaylist] = useState<Schema<'Playlist'>>();
  const [playlistName, setPlaylistName] = useState('');
  const [playlistError, setPlaylistError] = useState('');
  const playlists = useQuery({queryKey: ['playlists'], queryFn: ({signal}) => api.playlists(signal)});
  const [sending, setSending] = useState(false);
  const [dragging, setDragging] = useState(false);
  const dragDepth = useRef(0);
  const picker = useRef<HTMLInputElement>(null);
  const canChoose = !sending && (target !== 'new' || Boolean(playlistName.trim()));
  const cache = useQueryClient();
  const recent = useInfiniteQuery({
    queryKey: ['imports'], initialPageParam: 0,
    queryFn: ({ pageParam, signal }) => api.importLog(pageParam, signal),
    getNextPageParam: (last, pages) => last.hasMore ? pages.length * 30 : undefined,
    refetchInterval: (q) => q.state.data?.pages.some((p) => p.items.some((i) => i.status === 'indexing')) ? 2500 : false,
  });
  const results = recent.data?.pages.flatMap((p) => p.items) ?? [];
  const indexedImports = results.filter((item) => item.status === 'ready').map((item) => item.id).join(',');
  useEffect(() => {
    if (!indexedImports) return;
    void cache.invalidateQueries({ predicate: (query) =>
      ['recent-import-tracks', 'tracks', 'home', 'artist', 'artists', 'album', 'albums', 'playlists', 'playlist', 'search', 'duplicates', 'music-service-status'].includes(String(query.queryKey[0])) });
  }, [cache, indexedImports]);
  function update(key: string, fields: Partial<UploadFile>) {
    setFiles((list) => list.map((row) => row.key === key ? { ...row, ...fields } : row));
  }
  async function send(batch: UploadFile[]) {
    setSending(true);
    for (const row of batch) {
      update(row.key, { state: 'sending' });
      try {
        const result = await api.addMusic(row.file, account, row.playlistId);
        update(row.key, { state: 'saved', result });
        await cache.invalidateQueries({ queryKey: ['imports'] });
        await cache.invalidateQueries({ queryKey: ['home'] });
      } catch (error) {
        update(row.key, { state: 'failed', error: importError(error) });
      }
    }
    setSending(false);
  }
  async function sendSelection(selection: File[]) {
    if (!selection.length) return;
    setSending(true);
    setPlaylistError('');
    try {
      let id = target;
      if (target === 'new') {
        const created = await api.createPlaylist({name: playlistName.trim(), ids: []});
        setCreatedPlaylist(created);
        id = created.id;
        setTarget(id);
        await cache.invalidateQueries({queryKey: ['playlists']});
      }
      const batch = selection.map((file): UploadFile => ({ file, key: crypto.randomUUID(), playlistId: id, state: 'waiting' }));
      setFiles((list) => [...list, ...batch]);
      await send(batch);
    } catch (error) {
      setPlaylistError(describe(error));
      setSending(false);
    }
  }
  const retryScan = useMutation({ mutationFn: api.retryImport, onSuccess: () => cache.invalidateQueries({queryKey: ['imports']}) });
  const failed = files.filter((row) => row.state === 'failed');
  return <>
    <PageTitle title={addLabel()} />
    <div className="import-panel">
      <div className="import-destination">
        <ListMusic size={22} aria-hidden="true" />
        <label className="destination-field"><span>{t('imports.playlistForAllFiles')}</span>
          <select value={target} onChange={(e) => setTarget(e.target.value)} disabled={sending}>
            <option value="">{t('imports.libraryOnly')}</option>
            <option value="new">{t('common.newPlaylist')}</option>
            {createdPlaylist && !playlists.data?.some((p) => p.id === createdPlaylist.id) && <option value={createdPlaylist.id}>{createdPlaylist.name}</option>}
            {playlists.data?.filter((p) => p.editable).map((p) => <option value={p.id} key={p.id}>{p.name}</option>)}
          </select>
        </label>
      </div>
      {target === 'new' && <label className="destination-field destination-name"><span>{t('common.playlistName')}</span>
        <input maxLength={120} value={playlistName} disabled={sending} onChange={(e) => setPlaylistName(e.target.value)} /></label>}
      {(playlistError || playlists.error) && <p className="form-error" role="alert">{playlistError || describe(playlists.error)}</p>}
      <div className={`upload-picker${dragging && canChoose ? ' is-dragging' : ''}`}
        onDragEnter={(e) => { if (e.dataTransfer.types.includes('Files')) { e.preventDefault(); dragDepth.current++; setDragging(true); } }}
        onDragOver={(e) => { e.preventDefault(); e.dataTransfer.dropEffect = canChoose ? 'copy' : 'none'; }}
        onDragLeave={() => { dragDepth.current = Math.max(0, dragDepth.current - 1); if (!dragDepth.current) setDragging(false); }}
        onDrop={(e) => { e.preventDefault(); dragDepth.current = 0; setDragging(false); if (canChoose) void sendSelection(Array.from(e.dataTransfer.files)); }}>
        <span className="upload-symbol" aria-hidden="true"><FileAudio2 size={26} /></span>
        <div className="upload-prompt"><strong>{t('imports.uploadAudioFiles')}</strong>
          <small><span className="drop-hint">{t('imports.dragFilesHereOrUseTheButton')} </span>{t('imports.upTo1GibPerFile')}</small></div>
        <Button className="primary" disabled={!canChoose} onClick={() => picker.current?.click()}><Upload size={18} />{t('imports.chooseAudioFiles')}</Button>
        <input ref={picker} type="file" accept="audio/*,.flac,.opus,.wv,.m4a,.wma" multiple hidden disabled={!canChoose}
          onChange={(e) => { const batch = Array.from(e.target.files ?? []); e.target.value = ''; void sendSelection(batch); }} />
      </div>
    </div>
    {files.length > 0 && <Section title={t('imports.selectedFiles')}>
      <ul className="import-list" aria-live="polite">{files.map((row) => <li key={row.key}>
        <FileAudio2 className="import-file-icon" size={19} aria-hidden="true" /><div className="import-file"><strong>{row.file.name}</strong><small>{formatNumber(row.file.size / 1048576, {maximumFractionDigits: 1})} MiB</small></div><div className="import-actions">
        {row.state === 'failed' ? <><span role="alert">{row.error}</span><Button disabled={sending} onClick={() => {void send([row]);}}>{t('imports.retryUpload')}</Button></>
          : row.state === 'saved' && row.result ? <>
            {row.result.duplicate && <span>{t('imports.alreadyUploaded')}</span>}
            <SelectedResult playlistId={row.playlistId} saved={row.result} current={results.find((item) => item.id === row.result?.id)} />
            <Link to={`/imports/${row.result.id}`}>{t('imports.importDetails')}</Link>
          </> : <span>{row.state === 'sending' ? t('imports.uploading') : t('imports.waiting')}</span>}
      </div></li>)}</ul>
      {failed.length > 1 && <Button disabled={sending} onClick={() => {void send(failed);}}>{t('imports.retryFailedFiles')}</Button>}
    </Section>}
    <Section title={t('imports.recentUploads')}>
      {recent.isPending ? <Loading /> : recent.error ? <Failure error={recent.error} retry={() => {void recent.refetch();}} />
        : results.length === 0 ? <State title={t('imports.noUploadsYet')} /> :
        <ul className="import-list">{results.map((item) => <li key={item.id}>
          <FileAudio2 className="import-file-icon" size={19} aria-hidden="true" /><div className="import-file"><strong>{item.fileName}</strong>
            <time dateTime={item.createdAt}>{calendar(new Date(item.createdAt))}</time></div>
          <div className="import-actions"><ResultStatus item={item} />
          {item.status === 'index_error' && <Button disabled={retryScan.isPending} onClick={() => retryScan.mutate(item.id)}>{t('imports.retryScan')}</Button>}
          </div>
        </li>)}</ul>}
      {retryScan.error && <p role="alert">{importError(retryScan.error)}</p>}
      {recent.hasNextPage && <Button onClick={() => { void recent.fetchNextPage(); }}>{t('imports.moreUploads')}</Button>}
    </Section>
  </>;
}

export function ImportView() {
  const {id = ''} = useParams();
  const result = useQuery({queryKey: ['import', id], queryFn: ({signal}) => api.importResult(id, signal),
    refetchInterval: (q) => q.state.data?.status === 'indexing' ? 2000 : false});
  const trackId = result.data?.trackId;
  const track = useQuery({queryKey: ['track', trackId], enabled: Boolean(trackId), queryFn: ({signal}) => api.track(trackId!, signal)});
  if (result.isPending) return <Loading />;
  if (result.error || !result.data) return <Failure error={result.error} />;
  return <>
    <PageTitle title={result.data.fileName} action={trackId
      ? <Link className="button" to={`/tracks/${encodeURIComponent(trackId)}`}>{t('imports.trackDetails')}</Link>
      : <Link to="/imports">{t('imports.recentUploads')}</Link>} />
    {result.data.status === 'ready' ? track.data ? <TrackList tracks={[track.data]} /> : track.error ? <Failure error={track.error} /> : <Loading /> : <ResultStatus item={result.data} />}
  </>;
}
