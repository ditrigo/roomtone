import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ListMusic } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { api, describe, type Album, type Schema } from '../api';
import { Button, Failure, Loading, Modal, PageTitle, Section } from '../components/ui';
import { problemMessage, t } from '../i18n';
import { useServerInfo } from '../server-info';
import { formatNumber } from '../format';

type Job = Schema<'MetadataJob'>;
type Scope = Schema<'MetadataScope'>;
const queryKey = ['metadata-job'] as const;
const scopes = [
  { value: 'all', label: 'metadata.entireLibrary' },
  { value: 'artists', label: 'metadata.allArtists' },
  { value: 'albums', label: 'common.allAlbums' },
  { value: 'tracks', label: 'common.allTracks' },
] as const satisfies ReadonlyArray<{ value: Exclude<Scope, 'albumTracks'>; label: string }>;

const jobStates = {
  running: 'metadata.fillingInMetadata',
  waiting: 'metadata.waitingToResume',
  stopping: 'metadata.stopping',
  completed: 'metadata.finished',
  cancelled: 'metadata.stopped',
  failed: 'metadata.interrupted',
} as const satisfies Record<Job['state'], string>;

function isActive(job?: Job | null) {
  return job?.state === 'running' || job?.state === 'stopping' || job?.state === 'waiting';
}

function useMetadataJob() {
  const cache = useQueryClient();
  const lastCompleted = useRef('');
  const query = useQuery({
    queryKey,
    queryFn: ({ signal }) => api.metadataJob(signal),
    refetchInterval: (entry) => isActive(entry.state.data?.job) ? 1400 : false,
  });
  const job = query.data?.job;
  useEffect(() => {
    if (!job || !job.updated || isActive(job) || lastCompleted.current === job.id) return;
    lastCompleted.current = job.id;
    void cache.invalidateQueries({ predicate: (entry) => ['artist', 'artists', 'album', 'albums', 'track', 'tracks',
      'search', 'home', 'favorites', 'playlist', 'recent-import-tracks', 'duplicates', 'artist-discovery'].includes(String(entry.queryKey[0])) });
  }, [cache, job]);
  const start = useMutation({
    mutationFn: api.startMetadataJob,
    onSuccess: async (created) => {
      await cache.cancelQueries({ queryKey });
      cache.setQueryData(queryKey, { job: created });
    },
    onError: () => { void cache.invalidateQueries({ queryKey }); },
  });
  const stop = useMutation({
    mutationFn: api.stopMetadataJob,
    onSuccess: () => cache.invalidateQueries({ queryKey }),
  });
  return { query, job, start, stop };
}

function JobProgress({ job, onStop, stopping }: { job: Job; onStop: () => void; stopping: boolean }) {
  const counts = [
    [t('metadata.updated'), job.updated],
    [t('metadata.alreadyFilled'), job.existing],
    [t('metadata.noMatch'), job.unmatched],
    [t('metadata.needsReview'), job.ambiguous],
    [t('metadata.errors'), job.errors],
  ] as const;
  const reason = {
    unmatched: t('metadata.noMatch'),
    ambiguous: t('metadata.multipleMatches'),
    error: t('metadata.lookupFailed'),
  };
  const waiting = {
    metadata_waiting_provider: 'metadata.waitingProvider',
    metadata_waiting_owner: 'metadata.waitingOwner',
    metadata_waiting_catalog: 'metadata.waitingCatalog',
  } as const;
  const waitingMessage = job.error && waiting[job.error as keyof typeof waiting];
  const error = job.error && (waitingMessage ? t(waitingMessage) : problemMessage(job.error));
  const scopeLabel = t(scopes.find((item) => item.value === job.scope)?.label ?? 'metadata.tracksInThisAlbum');
  return <div className="metadata-progress">
    <div className="metadata-progress-heading">
      <div>
        <strong role="status">{t(jobStates[job.state])}</strong>
        <p className="muted">{scopeLabel}{job.total > 0 && ` · ${formatNumber(job.processed)} / ${formatNumber(job.total)}`}</p>
      </div>
      {isActive(job) && <Button disabled={stopping || job.state === 'stopping'} onClick={onStop}>{t('metadata.stop')}</Button>}
    </div>
    {isActive(job) && <progress aria-label={t('metadata.metadataProgress')}
      value={job.total > 0 ? job.processed : undefined} max={job.total || undefined} />}
    {job.error && <p className={waitingMessage ? 'muted' : 'form-error'} role={waitingMessage ? 'status' : 'alert'}>
      {error || t('metadata.theJobCouldNotFinishTryAgain')}
    </p>}
    <dl className="metadata-counts">{counts.map(([label, count]) => <div key={label}><dt>{label}</dt><dd>{formatNumber(count)}</dd></div>)}</dl>
    {Boolean(job.issues?.length) && <details className="metadata-issues">
      <summary>{t('metadata.recordsToReview')}</summary>
      <ul>{job.issues?.map((issue) => <li key={`${issue.kind}:${issue.id}`}>
        <Link to={`/${issue.kind}s/${encodeURIComponent(issue.id)}`}>{issue.title}</Link><span className="muted">{reason[issue.reason]}</span>
      </li>)}</ul>
    </details>}
  </div>;
}

export function MetadataJobsView() {
  const service = useServerInfo();
  if (service.isPending) return <Loading />;
  if (service.error && !service.data) return <Failure error={service.error} retry={() => { void service.refetch(); }} />;
  return <MetadataJobs providerEnabled={Boolean(service.data?.metadataProvider)} />;
}

function MetadataJobs({ providerEnabled }: { providerEnabled: boolean }) {
  const { query, job, start, stop } = useMetadataJob();
  const [scope, setScope] = useState<Scope>('all');
  return <>
    <PageTitle title={t('common.bulkMetadata')} />
    {providerEnabled ? <Section title={t('metadata.fillFromProvider')}>
      <div className="metadata-job-panel">
        <p className="muted">{t('metadata.fillDescription')}</p>
        <form className="metadata-job-form" onSubmit={(event) => {
          event.preventDefault();
          start.mutate({ scope });
        }}>
          <label>{t('metadata.whatToFill')}
            <select value={scope} onChange={(event) => setScope(event.target.value as Scope)}>
              {scopes.map((item) => <option key={item.value} value={item.value}>{t(item.label)}</option>)}
            </select>
          </label>
          <Button className="primary" type="submit" disabled={query.isPending || start.isPending || isActive(job)}>
            {t('metadata.startFillingMetadata')}
          </Button>
        </form>
        {(start.error || stop.error) && <p className="form-error" role="alert">{describe(start.error || stop.error)}</p>}
      </div>
    </Section> : <p role="status">{t('metadata.providerDisabled')}</p>}
    {query.isPending ? <Loading /> : query.error && !job ? <Failure error={query.error} retry={() => { void query.refetch(); }} />
      : job && <Section title={t('metadata.latestJob')}>
        <JobProgress job={job} onStop={() => stop.mutate(job.id)} stopping={stop.isPending} />
      </Section>}
  </>;
}

export function AlbumMetadataAction({ album }: { album: Album }) {
  const provider = useServerInfo().data?.metadataProvider;
  return provider ? <AlbumMetadataDialog album={album} provider={provider} /> : null;
}

function AlbumMetadataDialog({ album, provider }: { album: Album; provider: string }) {
  const [open, setOpen] = useState(false);
  const { query, job, start, stop } = useMetadataJob();
  const linked = album.sourceMetadata?.provider === provider;
  const forAlbum = job?.scope === 'albumTracks' && job.albumId === album.id;
  const title = t('metadata.fillTrackMetadata');
  return <>
    <Button onClick={() => setOpen(true)}><ListMusic size={16} aria-hidden="true" />{title}</Button>
    {open && <Modal title={title} onClose={() => setOpen(false)}>
      {linked
        ? <p className="muted">{t('metadata.roomtoneWillLookForTheLocalTracks')}</p>
        : <p className="muted">{t('metadata.linkMatchingRelease')}</p>}
      {query.isPending && <Loading />}
      {query.error && !job && <Failure error={query.error} retry={() => { void query.refetch(); }} />}
      {isActive(job) && !forAlbum && <p className="muted">
        <Link to="/metadata">{t('metadata.aMetadataJobIsAlreadyRunningView')}</Link>
      </p>}
      {forAlbum && <JobProgress job={job} onStop={() => stop.mutate(job.id)} stopping={stop.isPending} />}
      {(start.error || stop.error) && <p className="form-error" role="alert">{describe(start.error || stop.error)}</p>}
      <div className="form-actions">
        <Button onClick={() => setOpen(false)}>{t('common.close')}</Button>
        {linked && <Button className="primary" disabled={query.isPending || start.isPending || isActive(job)}
          onClick={() => start.mutate({ scope: 'albumTracks', albumId: album.id })}>{t('metadata.startFillingMetadata')}</Button>}
      </div>
    </Modal>}
  </>;
}
