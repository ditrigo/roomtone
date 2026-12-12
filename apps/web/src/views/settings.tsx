import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { AudioLines, ChartNoAxesColumn, Clock3, Code, Database, Gauge, LogOut, MonitorSmartphone, ShieldCheck, UserRoundPlus } from 'lucide-react';
import { useState, useSyncExternalStore } from 'react';
import { Link } from 'react-router-dom';
import { api, describe } from '../api';
import type { Schema, SessionResponse } from '../api';
import { useNotice } from '../components/feedback';
import { Button, Failure, Loading, Modal, PageTitle, Section, State } from '../components/ui';
import { calendar, formatNumber, timeLabel } from '../format';
import { t } from '../i18n';
import { usePlayer } from '../player/context';
import { EqualizerControl } from '../player/equalizer-control';
import { sourceCodeURL } from '../server-info';

const qualityProfiles = [
  ['wifiQuality', 'settings.wiFiAndWiredAudio'],
  ['mobileQuality', 'settings.mobileDataAudio'],
  ['downloadQuality', 'settings.androidDownloads'],
] as const;

export function SettingsView({ identity, onSignOut }: { identity: SessionResponse; onSignOut: () => void }) {
  const cache = useQueryClient();
  const notify = useNotice();
  const player = usePlayer();
  const saveData = useSyncExternalStore(player.subscribe, () => player.getSnapshot().saveData);
  const query = useQuery({ queryKey: ['settings'], queryFn: ({ signal }) => api.settings(signal) });
  const sessions = useQuery({ queryKey: ['sessions'], queryFn: ({ signal }) => api.sessions(signal) });
  const [target, setTarget] = useState<Schema<'Session'> | null>(null);
  const change = useMutation({
    mutationFn: api.saveSettings,
    onSuccess: (settings) => cache.setQueryData(['settings'], settings),
    onError: (error) => notify(describe(error), true),
  });
  const revoke = useMutation({
    mutationFn: api.revoke,
    onSuccess: () => {
      setTarget(null);
      void cache.invalidateQueries({ queryKey: ['sessions'] });
      notify(t('settings.sessionSignedOut'));
    },
  });
  const settings = query.data;
  return <>
    <PageTitle title={t('common.settings')} description={t('settings.signedInAs', { username: identity.user.name })} action={<Button onClick={onSignOut}><LogOut size={18} />{t('settings.signOut')}</Button>} />
    <Section title={t('settings.playback')}>
      <div className="settings-panel">
        <label className="setting-row">
          <Gauge size={21} /><span><strong>{t('settings.dataSaverInThisBrowser')}</strong>
            <small>{t('settings.usesMp3UpTo96KbpsOn')}</small></span>
          <input type="checkbox" role="switch" checked={saveData} onChange={(event) => player.setSaveData(event.target.checked)} />
        </label>
        {query.isPending ? <Loading /> : query.error && !settings ? <Failure error={query.error} retry={() => { void query.refetch(); }} />
        : settings && <>
          {qualityProfiles.map(([key, label]) => <label className="setting-row quality-profile" key={key}>
            <AudioLines size={21} /><span><strong>{t(label)}</strong>
              {key === 'mobileQuality' && <small>{t('settings.onTheWebThisAppliesWhenThe')}</small>}
              {key === 'downloadQuality' && <small>{t('settings.appliesToNewDownloads')}</small>}
            </span>
            <select value={settings[key] ?? (key === 'downloadQuality' ? 'original' : settings.streamQuality)} disabled={change.isPending}
              onChange={(event) => change.mutate({ [key]: event.target.value as Schema<'AudioQuality'> })}>
              <option value="original">{t('settings.original')}</option>
              <option value="compatible">{t('settings.mp3UpTo192Kbps')}</option>
              <option value="economy">{t('settings.mp3UpTo96Kbps')}</option>
            </select>
          </label>)}
          <label className="setting-row">
            <AudioLines size={21} /><span><strong>{t('settings.crossfade')}</strong><small>{t('settings.overlapTheEndOfOneTrackWith')}</small></span>
            <input type="checkbox" role="switch" checked={settings.crossfade ?? false} disabled={change.isPending}
              onChange={(event) => change.mutate({crossfade: event.target.checked})} />
          </label>
          <label className="setting-row">
            <Clock3 size={21} /><span><strong>{t('settings.reportPlaysToNavidrome')}</strong><small>{t('settings.scrobbleDescription')}</small></span>
            <input type="checkbox" role="switch" checked={settings.scrobble} disabled={change.isPending}
              onChange={(event) => change.mutate({ scrobble: event.target.checked })} />
          </label>
        </>}
      </div>
    </Section>
    <EqualizerControl />
    <Section title={t('settings.account')}>
      <div className="settings-panel">
        <a className="setting-row" href={sourceCodeURL}><Code size={21} /><span><strong>{t('app.sourceCode')}</strong></span></a>
        <a className="setting-row" href="/android"><MonitorSmartphone size={21} /><span><strong>Roomtone · Android</strong></span></a>
        <Link className="setting-row" to="/history"><Clock3 size={21} /><span><strong>{t('settings.listeningHistory')}</strong></span></Link>
        <Link className="setting-row" to="/stats"><ChartNoAxesColumn size={21} /><span><strong>{t('common.listeningStats')}</strong></span></Link>
        {identity.user.role === 'admin' && <Link className="setting-row" to="/users"><ShieldCheck size={21} /><span><strong>{t('settings.manageUsers')}</strong></span></Link>}
        {identity.user.role === 'admin' && <Link className="setting-row" to="/metadata"><Database size={21} /><span><strong>{t('common.bulkMetadata')}</strong></span></Link>}
      </div>
    </Section>
    {identity.user.role === 'admin' && <MusicServiceStatus />}
    <Section title={t('settings.signedInDevices')}>
      {sessions.isPending ? <Loading /> : sessions.error && !sessions.data ? <Failure error={sessions.error} retry={() => { void sessions.refetch(); }} />
        : <div className="settings-panel">{sessions.data?.map((session) => <div className="setting-row" key={session.id}>
          <MonitorSmartphone size={21} /><span><strong>{session.device}{session.current ? t('settings.thisDevice') : ''}</strong>
            <small>{t('settings.lastActive')} {calendar(session.lastSeen)} · {t('settings.expires')} {calendar(session.expiresAt)}</small>
          </span>
          {!session.current && <Button onClick={() => { revoke.reset(); setTarget(session); }}>{t('settings.revokeAccess')}</Button>}
        </div>)}</div>}
    </Section>
    {target && <Modal title={t('settings.revokeSession')} onClose={() => setTarget(null)}>
      <p className="muted">{t('settings.revokeDeviceConfirmation', { device: target.device })}</p>
      {revoke.error && <p className="form-error" role="alert">{describe(revoke.error)}</p>}
      <div className="form-actions"><Button onClick={() => setTarget(null)}>{t('common.cancel')}</Button>
        <Button className="danger" disabled={revoke.isPending} onClick={() => revoke.mutate(target.id)}>{t('settings.revokeAccess')}</Button></div>
    </Modal>}
  </>;
}

export function UsersView() {
  const query = useQuery({ queryKey: ['users'], queryFn: ({ signal }) => api.users(signal) });
  const cache = useQueryClient();
  const notify = useNotice();
  const [creating, setCreating] = useState(false);
  const [name, setName] = useState('');
  const [password, setPassword] = useState('');
  const [createAccount, setCreateAccount] = useState(false);
  const [role, setRole] = useState<Schema<'Role'>>('listener');
  const add = useMutation({
    mutationFn: () => api.addUser({ name: name.trim(), role, password, createAccount }),
    onSuccess: () => {
      void cache.invalidateQueries({ queryKey: ['users'] });
      setCreating(false);
      setName('');
      setPassword('');
      setCreateAccount(false);
      setRole('listener');
      notify(t('settings.roomtoneAccessGranted'));
    },
  });
  const update = useMutation({
    mutationFn: ({ user, change }: { user: Schema<'User'>; change: Schema<'UserChange'> }) => api.updateUser(user.name, change),
    onSuccess: (saved) => {
      cache.setQueryData<Schema<'User'>[]>(['users'], (previous) => previous?.map((item) => item.name === saved.name ? saved : item));
      void cache.invalidateQueries({ queryKey: ['session'] });
    },
    onError: (error) => notify(describe(error), true),
  });
  return <>
    <PageTitle title={t('settings.users')} description={t('settings.createAMusicAccountOrLinkAn')} action={
      <Button className="primary" onClick={() => { add.reset(); setPassword(''); setCreating(true); }}><UserRoundPlus size={19} />{t('settings.addUser')}</Button>} />
    {query.isPending ? <Loading /> : query.error && !query.data ? <Failure error={query.error} retry={() => { void query.refetch(); }} />
      : !query.data?.length ? <State title={t('settings.noUsersFound')} />
        : <div className="settings-panel">
          {query.data.map((item) => <div className="setting-row user-row" key={item.name}>
            <span className="user-symbol" aria-hidden="true">{item.name[0]?.toUpperCase()}</span>
            <span><strong>{item.name}</strong><small>{item.enabled ? t('settings.active') : t('settings.disabled')}</small></span>
            <select aria-label={t('settings.userRole', { username: item.name })} value={item.role} disabled={update.isPending}
              onChange={(event) => update.mutate({ user: item, change: { role: event.target.value as Schema<'Role'> } })}>
              <option value="listener">{t('settings.listener')}</option><option value="admin">{t('settings.administrator')}</option>
            </select>
            <Button disabled={update.isPending} onClick={() => update.mutate({ user: item, change: { enabled: !item.enabled } })}>
              {item.enabled ? t('settings.disable') : t('settings.enable')}
            </Button>
          </div>)}
        </div>}
    {creating && <Modal title={t('settings.addUser')} onClose={() => { setPassword(''); setCreating(false); }}>
      <form className="dialog-form" onSubmit={(event) => {
        event.preventDefault();
        if (name.trim() && password) add.mutate();
      }}>
        <label htmlFor="user-account-mode">{t('settings.musicAccount')}</label>
        <select id="user-account-mode" value={createAccount ? 'create' : 'link'} onChange={(event) => {
          setCreateAccount(event.target.value === 'create');
          setPassword('');
          add.reset();
        }}>
          <option value="link">{t('settings.linkExistingAccount')}</option>
          <option value="create">{t('settings.createNewAccount')}</option>
        </select>
        <label htmlFor="new-user">{t('common.username')}</label>
        <input id="new-user" autoFocus value={name} autoComplete="off" maxLength={64} required onChange={(event) => setName(event.target.value)} />
        <label htmlFor="new-user-password">{createAccount ? t('settings.newPassword') : t('settings.accountPassword')}</label>
        <input id="new-user-password" type="password" autoComplete={createAccount ? 'new-password' : 'off'}
          value={password} minLength={createAccount ? 12 : 1} maxLength={1024} required onChange={(event) => setPassword(event.target.value)} />
        <small className="muted">{createAccount ? t('settings.useAtLeast12CharactersTheUser')
          : t('settings.verifyCredentialsDescription')}</small>
        <label htmlFor="new-role">{t('settings.role')}</label>
        <select id="new-role" value={role} onChange={(event) => setRole(event.target.value as Schema<'Role'>)}>
          <option value="listener">{t('settings.listener')}</option><option value="admin">{t('settings.administrator')}</option>
        </select>
        {add.error && <p className="form-error" role="alert">{describe(add.error)}</p>}
        <div className="form-actions"><Button onClick={() => setCreating(false)}>{t('common.cancel')}</Button>
          <Button type="submit" className="primary" disabled={add.isPending || !name.trim() || !password}>
            {createAccount ? t('settings.createAccount') : t('settings.grantAccess')}</Button></div>
      </form>
    </Modal>}
  </>;
}

const scanStates = {
  credentials_invalid: 'settings.reconnectYourMusicAccount',
  unavailable: 'settings.musicServiceUnavailable',
  scanning: 'settings.scanningTheLibrary',
  scan_error: 'settings.libraryScanFailed',
  waiting: 'settings.waitingForTheFirstLibraryScan',
  empty: 'settings.theScanFinishedNoAudioTracksWere',
  ready: 'settings.theMusicServiceIsAvailable',
} as const satisfies Record<Schema<'MusicServiceStatus'>['state'], string>;

const externalStates = {
  readable: 'settings.theExternalMusicFolderIsReadable',
  empty: 'settings.theExternalMusicFolderIsEmpty',
  unavailable: 'settings.externalMusicUnavailable',
  unconfigured: 'settings.noExternalMusicFolderIsConfigured',
} as const satisfies Record<Schema<'MusicServiceStatus'>['externalDirectory'], string>;

function MusicServiceStatus() {
  const query = useQuery({
    queryKey: ['music-service-status'], queryFn: ({ signal }) => api.musicServiceStatus(signal),
    refetchInterval: ({ state }) => ['scanning', 'waiting'].includes(state.data?.state ?? '') || (state.data?.imports?.count ?? 0) > 0 || (state.data?.analysis?.pending ?? 0) > 0 ? 2500 : false,
  });
  const status = query.data;
  const statusUpdatedAt = query.dataUpdatedAt;
  const last = status?.lastImport;
  const diagnosis = {
    source_unavailable: 'settings.analysisSourceUnavailable',
    source_changed: 'settings.analysisSourceChanged',
    decode_failed: 'settings.analysisDecodeFailed',
  } as const;
  return <Section title={t('settings.musicService')} action={
    <Button onClick={() => { void query.refetch(); }} disabled={query.isFetching}>{t('settings.refreshStatus')}</Button>
  }>
    {query.isPending ? <Loading /> : !status ? <Failure error={query.error} retry={() => { void query.refetch(); }} /> : <div className="settings-panel">
      <div className="setting-row">
        <Clock3 size={21} /><span>{t('settings.checkedAt')} {new Date(statusUpdatedAt).toLocaleTimeString()}
          {query.isError && <small role="alert">{t('settings.staleStatus')}</small>}
        </span>
        <Button onClick={() => {
          // Explicitly exclude paths, filenames, account details and service error messages.
          const report = {
            checkedAt: new Date(statusUpdatedAt).toISOString(), state: status.state,
            version: status.build?.version, revision: status.build?.revision,
            storage: status.storage?.map(({ area, freeBytes }) => ({ area, freeBytes })),
            pendingImports: status.imports?.count,
            analysis: status.analysis && { pending: status.analysis.pending, completed: status.analysis.completed, failed: status.analysis.failed },
          };
          const link = document.createElement('a');
          link.href = URL.createObjectURL(new Blob([JSON.stringify(report, null, 2)], { type: 'application/json' }));
          link.download = 'roomtone-status.json';
          link.click();
          setTimeout(() => URL.revokeObjectURL(link.href), 1000);
        }}>{t('settings.exportStatus')}</Button>
      </div>
      <div className="setting-row"><Database size={21} /><div>
        <strong>{t(scanStates[status.state])}</strong>
        <p>{t(externalStates[status.externalDirectory])}</p>
        {status.scan && <p>
          {t('settings.tracksFound')} {formatNumber(status.scan.count)}
          {Date.parse(status.scan.lastScan) > 0 && <> · {t('settings.lastScan')} {calendar(Date.parse(status.scan.lastScan))}</>}
        </p>}
        {status.reason && <small>{status.reason}</small>}
      </div></div>
      {status.build && <div className="setting-row"><Code size={21} /><span>
        <strong>{t('settings.serverBuild')}</strong>
        <small>{[status.build.version, status.build.revision.slice(0, 12)].filter(Boolean).join(' · ')}</small>
      </span></div>}
      {status.storage && <div className="setting-row"><Database size={21} /><span>
        <strong>{t('settings.freeStorage')}</strong>
        {status.storage.map(({ area, freeBytes }) => <small key={area}>
          {t(area === 'database' ? 'settings.databaseStorage' : 'settings.importStorage')} · {freeBytes == null
            ? t('settings.storageUnavailable') : t('settings.freeGiB', { number: formatNumber(freeBytes / 1024 ** 3, { maximumFractionDigits: 2 }) })}
        </small>)}
      </span></div>}
      {status.analysis && <div className="setting-row"><AudioLines size={21} /><div>
        <strong>{t('settings.audioAnalysis')}</strong>
        <p>{t('settings.analysisCounts', { pending: formatNumber(status.analysis.pending), completed: formatNumber(status.analysis.completed), failed: formatNumber(status.analysis.failed) })}</p>
        {!!status.analysis.recentFailures?.length && <details>
          <summary>{t('settings.analysisFailures')}</summary>
          <ul>{status.analysis.recentFailures.map((failure) => <li key={failure.trackId}>
            {failure.file} · {t(diagnosis[failure.code])}
          </li>)}</ul>
        </details>}
      </div></div>}
      <Link to="/imports" className="setting-row">
        <AudioLines size={21} /><span><strong>{t('settings.lastImport')}</strong>
          <small>{last ? [last.fileName, last.status === 'ready' ? t('settings.ready') : last.status === 'indexing'
            ? t('settings.indexing') : t('settings.indexingFailed')].join(' · ')
            : t('settings.noImportsYet')}</small>
          {status.imports && <small>{t('settings.pendingImports', { count: formatNumber(status.imports.count) })}
            {status.imports.oldestAt && <> · {t('settings.oldestPendingImport', { time: timeLabel(Math.max(0, statusUpdatedAt - status.imports.oldestAt)) })}</>}
          </small>}
        </span>
      </Link>
    </div>}
  </Section>;
}
