import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { AudioLines, ChartNoAxesColumn, Clock3, Disc3, Heart, Home, LibraryBig, ListMusic, Plus, Search, Settings as SettingsIcon, UsersRound, WifiOff, X } from 'lucide-react';
import { startTransition, useOptimistic, useEffect, useRef, useState, useSyncExternalStore } from 'react';
import { Link, NavLink, Route, Routes, useLocation, useNavigate } from 'react-router-dom';
import { ApiError, api, describe } from './api';
import type { SessionResponse } from './api';
import { linkTo } from './components/collection';
import { Feedback, useNotice } from './components/feedback';
import { t } from './i18n';
import { Brand, Button, Failure, IconButton, Loading, State } from './components/ui';
import { PlayerProvider, usePlayer } from './player/context';
import { PlayerBar } from './player/controls';
import { ImportsView, ImportView, AddMusicLink } from './views/imports';
import { PhoneSetup } from './views/phone';
import { HistoryView, StatsView } from './views/activity';
import { AlbumsView, AlbumView, ArtistsView, ArtistView, FavoritesView, HomeView, SearchView } from './views/library';
import { PlaylistForm, PlaylistsView, PlaylistView } from './views/playlists';
import { SettingsView, UsersView } from './views/settings';
import { MetadataJobsView } from './views/metadata-jobs';
import { sourceCodeURL, useServerInfo } from './server-info';
import { DuplicatesView, RecentTracksView, TracksView, TrackView } from './views/tracks';

const sessionKey = ['session'];

function sessionQuery(signal: AbortSignal) {
  return api.currentSession(signal).catch((error: unknown) => {
    if (error instanceof ApiError && error.status === 401) {
      return error.code === 'unauthorized' ? null : { reason: describe(error) };
    }
    throw error;
  });
}

export function App() {
  const { pathname } = useLocation();
  return /^\/android\/?$/.test(pathname) ? <PhoneSetup /> : <SessionApp />;
}

function SessionApp() {
  const cache = useQueryClient();
  const [sessionMessage, setSessionMessage] = useState('');
  const session = useQuery({ queryKey: sessionKey, queryFn: ({ signal }) => sessionQuery(signal), retry: false });
  const signedOut = () => {
    setSessionMessage('');
    cache.removeQueries({ predicate: (query) => query.queryKey[0] !== 'session' });
    cache.setQueryData(sessionKey, null);
  };
  useEffect(() => {
    function expired(event: Event) {
      const error = (event as CustomEvent<unknown>).detail;
      setSessionMessage(error instanceof ApiError ? describe(error)
        : t('app.yourSessionEndedSignInAgainTo'));
      cache.removeQueries({ predicate: (query) => query.queryKey[0] !== 'session' });
      cache.setQueryData(sessionKey, null);
    }
    window.addEventListener('roomtone:session-expired', expired);
    return () => window.removeEventListener('roomtone:session-expired', expired);
  }, [cache]);

  if (session.isPending) return <div className="boot"><Brand /><Loading label={t('app.checkingSession')} /></div>;
  if (session.error && !session.data) return <div className="boot"><Brand /><Failure error={session.error} retry={() => { void session.refetch(); }} /></div>;
  if (!session.data || 'reason' in session.data) {
    return <SignIn message={sessionMessage || session.data?.reason || ''} onSignIn={(identity) => {
      setSessionMessage('');
      cache.setQueryData(sessionKey, identity);
    }} />;
  }
  return <Feedback key={session.data.session.id}><PlayerProvider username={session.data.user.name}>
    <Shell identity={session.data} onSignOut={signedOut} />
  </PlayerProvider></Feedback>;
}

function SignIn({ onSignIn, message }: { onSignIn: (identity: SessionResponse) => void; message: string }) {
  const service = useServerInfo();
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const login = useMutation({
    mutationFn: () => api.signIn({
      username: username.trim(), password,
      device: /Android|iPhone|Mobile/i.test(navigator.userAgent) ? t('app.mobileBrowser') : t('common.webBrowser'),
    }),
    onSuccess: onSignIn,
  });
  return <main className="login-page">
    <div className="login-form-wrap">
      <Brand />
      <div className="login-content">
        <h1>{t('app.signInTitle')}</h1>
        <p>{t('app.useYourMusicAccountToOpenYour')}</p>
        {message && <p className="form-error" role="status">{message}</p>}
        {service.data?.setup === 'needs_owner' && <div className="login-setup" role="status">
          <strong>{t('app.serverReady')}</strong>
          <p>{t('app.runTheFollowingCommandOnTheServer')}</p>
          <code>./scripts/setup-owner</code>
        </div>}
        {service.data?.setup === 'unavailable' && <p className="form-error" role="status">
          {t('app.startMusicService')}
        </p>}
        <form onSubmit={(event) => {
          event.preventDefault();
          if (username.trim() && password) login.mutate();
        }}>
          <label htmlFor="username">{t('common.username')}</label>
          <input required id="username" autoComplete="username" maxLength={64} value={username} onChange={(event) => setUsername(event.target.value)} />
          <label htmlFor="password">{t('app.password')}</label>
          <input required id="password" type="password" autoComplete="current-password" maxLength={1024} value={password}
            onChange={(event) => setPassword(event.target.value)} />
          {login.error && <p className="form-error" role="alert">{describe(login.error)}</p>}
          <Button type="submit" className="primary" disabled={login.isPending || !username.trim() || !password}>{login.isPending ? t('app.signingIn') : t('app.signInButton')}</Button>
        </form>
        <p><a href={sourceCodeURL}>{t('app.sourceCode')}</a></p>
      </div>
    </div>
    <div className="login-art" aria-hidden="true"><div className="login-record"><div><AudioLines size={56} strokeWidth={1.6} /></div></div></div>
  </main>;
}

function subscribeNetwork(fn: () => void) {
  window.addEventListener('online', fn);
  window.addEventListener('offline', fn);
  return () => {
    window.removeEventListener('online', fn);
    window.removeEventListener('offline', fn);
  };
}
const onlineSnapshot = () => navigator.onLine;

const nav = [
  { to: '/', label: 'common.listenNow', icon: Home },
  { to: '/albums', label: 'common.albums', icon: Disc3 },
  { to: '/artists', label: 'common.artists', icon: UsersRound },
  { to: '/tracks', label: 'common.allTracks', icon: ListMusic },
  { to: '/favorites', label: 'common.favorites', icon: Heart },
  { to: '/history', label: 'common.history', icon: Clock3 },
  { to: '/stats', label: 'app.listeningStats', icon: ChartNoAxesColumn },
] as const;

function Sidebar({ onCreate }: { onCreate: () => void }) {
  const playlists = useQuery({ queryKey: ['playlists'], queryFn: ({ signal }) => api.playlists(signal) });
  return <aside className="sidebar">
    <Link className="sidebar-brand" to="/" aria-label={t('common.roomtoneHome')}><Brand /></Link>
    <nav aria-label={t('app.mainNavigation')}>
      <p className="nav-label">{t('common.library')}</p>
      {nav.map(({ to, label, icon: Icon }) => <NavLink key={to} to={to} end={to === '/'}><Icon size={19} /><span>{t(label)}</span></NavLink>)}
      <div className="nav-group-title">
        <NavLink to="/playlists"><ListMusic size={18} /><span>{t('common.playlists')}</span></NavLink>
        <IconButton label={t('common.newPlaylist')} onClick={onCreate}><Plus size={18} /></IconButton>
      </div>
      <div className="playlist-shortcuts">
        {playlists.data?.slice(0, 14).map((item) => <NavLink key={item.id} to={linkTo.playlist(item.id)} className="ellipsis" title={item.name}>{item.name}</NavLink>)}
      </div>
    </nav>
    <NavLink className="sidebar-settings" to="/settings"><SettingsIcon size={19} /><span>{t('common.settings')}</span></NavLink>
  </aside>;
}

function Topbar({ username, online, admin }: { username: string; online: boolean; admin: boolean }) {
  const input = useRef<HTMLInputElement>(null);
  const navigate = useNavigate();
  const location = useLocation();
  const addressText = location.pathname === '/search' ? new URLSearchParams(location.search).get('q') ?? '' : '';
  // Keep the controlled input ahead of router renders during rapid typing.
  const [text, setText] = useOptimistic(addressText);
  const search = (value: string, replace = true) => {
    startTransition(() => {
      setText(value);
      void navigate(`/search${value ? `?q=${encodeURIComponent(value)}` : ''}`, { replace });
    });
  };
  useEffect(() => {
    const shortcut = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && (event.key.toLowerCase() === 'k' || event.code === 'KeyK')) {
        event.preventDefault();
        input.current?.focus();
      }
    };
    const focus = () => input.current?.focus();
    if (location.pathname === '/search' && !location.search) input.current?.focus();
    window.addEventListener('keydown', shortcut);
    window.addEventListener('roomtone:focus-search', focus);
    return () => {
      window.removeEventListener('keydown', shortcut);
      window.removeEventListener('roomtone:focus-search', focus);
    };
  }, [location.pathname, location.search]);
  return <header className="topbar">
    <Link className="mobile-brand" to="/" aria-label={t('common.roomtoneHome')}><Brand /></Link>
    <form className="search-field" role="search" onSubmit={(event) => {
      event.preventDefault();
      search(text);
    }}>
      <Search size={20} />
      <input ref={input} aria-label={t('app.searchYourLibrary')} placeholder={t('common.search')} maxLength={120} value={text}
        onChange={(event) => search(event.target.value, location.pathname === '/search')} />
      {text ? <IconButton label={t('app.clearSearch')} onClick={() => { search(''); input.current?.focus(); }}><X size={16} /></IconButton> : <kbd>Ctrl K</kbd>}
    </form>
    <div className="topbar-end">
      {admin && <AddMusicLink compact />}
      {!online && <span className="offline-pill"><WifiOff size={16} />{t('app.offline')}</span>}
      <Link className="avatar" to="/settings" aria-label={t('app.accountSettings', { username })} title={username}>{username[0]?.toUpperCase()}</Link>
    </div>
  </header>;
}

function MobileNav() {
  return <nav className="mobile-nav" aria-label={t('app.mobileNavigation')}>
    <NavLink to="/" end><Home size={21} />{t('app.home')}</NavLink>
    <NavLink to="/search" onClick={() => window.dispatchEvent(new Event('roomtone:focus-search'))}><Search size={21} />{t('common.search')}</NavLink>
    <NavLink to="/albums" className={({ isActive }) => isActive || /^\/(artists|playlists|tracks|duplicates)/.test(window.location.pathname) ? 'active' : ''}><LibraryBig size={21} />{t('common.library')}</NavLink>
    <NavLink to="/favorites"><Heart size={21} />{t('common.favorites')}</NavLink>
  </nav>;
}

function Shell({ identity, onSignOut }: { identity: SessionResponse; onSignOut: () => void }) {
  const [creating, setCreating] = useState(false);
  const admin = identity.user.role === 'admin';
  const player = usePlayer();
  const notice = useNotice();
  const location = useLocation();
  const online = useSyncExternalStore(subscribeNetwork, onlineSnapshot);
  const settings = useQuery({ queryKey: ['settings'], queryFn: ({ signal }) => api.settings(signal) });
  const signOut = useMutation({ mutationFn: api.signOut, onSuccess: onSignOut, onError: (error) => notice(describe(error), true) });
  const crossfade = settings.data?.crossfade ?? false;
  useEffect(() => player.setCrossfade(crossfade), [player, crossfade]);
  const wifiQuality = settings.data?.wifiQuality ?? settings.data?.streamQuality;
  const mobileQuality = settings.data?.mobileQuality ?? settings.data?.streamQuality;
  useEffect(() => {
    if (wifiQuality && mobileQuality) player.setQuality(wifiQuality, mobileQuality);
  }, [player, wifiQuality, mobileQuality]);
  useEffect(() => { window.scrollTo(0, 0); }, [location.pathname]);

  return <div className="app">
    <a className="skip-link" href="#main">{t('app.skipToContent')}</a>
    <Sidebar onCreate={() => setCreating(true)} />
    <div className="main-frame">
      <Topbar admin={identity.user.role === 'admin'} username={identity.user.name} online={online} />
      <main className="main-content" id="main" tabIndex={-1}>
        {!online && <div className="offline-banner" role="status"><WifiOff size={19} /><span>{t('app.reconnectToSync')}</span></div>}
        <Routes>
          <Route path="/" element={<HomeView admin={identity.user.role === 'admin'} />} />
          <Route path="/imports" element={identity.user.role === 'admin' ? <ImportsView account={identity.user.name} /> : <State title={t('app.administratorAccessRequired')} />} />
          <Route path="/imports/:id" element={identity.user.role === 'admin' ? <ImportView /> : <State title={t('app.administratorAccessRequired')} />} />
          <Route path="/search" element={<SearchView />} />
          <Route path="/albums" element={<AlbumsView />} />
          <Route path="/albums/:id" element={<AlbumView admin={admin} />} />
          <Route path="/artists" element={<ArtistsView />} />
          <Route path="/artists/:id" element={<ArtistView admin={admin} />} />
          <Route path="/tracks" element={<TracksView admin={admin} />} />
          <Route path="/tracks/recent" element={<RecentTracksView admin={admin} />} />
          <Route path="/tracks/:id" element={<TrackView admin={admin} />} />
          <Route path="/duplicates" element={<DuplicatesView admin={admin} />} />
          <Route path="/favorites" element={<FavoritesView />} />
          <Route path="/history" element={<HistoryView />} />
          <Route path="/stats" element={<StatsView />} />
          <Route path="/playlists" element={<PlaylistsView onCreate={() => setCreating(true)} />} />
          <Route path="/playlists/:id" element={<PlaylistView />} />
          <Route path="/settings" element={<SettingsView identity={identity} onSignOut={() => signOut.mutate()} />} />
          <Route path="/metadata" element={admin ? <MetadataJobsView /> : <State title={t('app.administratorAccessRequired')} />} />
          <Route path="/users" element={identity.user.role === 'admin' ? <UsersView /> : <State title={t('app.administratorAccessRequired')} />} />
          <Route path="*" element={<State title={t('app.pageNotFound')} icon={<AudioLines size={22} />} action={<Link className="button" to="/">{t('app.backToYourLibrary')}</Link>} />} />
        </Routes>
      </main>
    </div>
    <PlayerBar />
    <MobileNav />
    {creating && <PlaylistForm onClose={() => setCreating(false)} />}
  </div>;
}
