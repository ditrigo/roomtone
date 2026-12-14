import type { components, paths } from './generated/api';
import { queueLimit } from './player/queue';
import { problemMessage, t } from './i18n';

export type Schema<T extends keyof components['schemas']> = components['schemas'][T];
export type Track = Schema<'Track'>;
export type Album = Schema<'Album'>;
export type Artist = Schema<'Artist'>;
export type Playlist = Schema<'Playlist'>;
export type PlaylistDetail = Schema<'PlaylistDetail'>;
export type Playback = Schema<'Playback'>;
export type PlaybackCursor = Schema<'PlaybackCursor'>;
export type PlaybackProgress = Schema<'PlaybackProgress'>;
export type Repeat = Schema<'Repeat'>;
export type Settings = Schema<'Settings'>;
export type SessionResponse = Schema<'SessionResponse'>;
export type FavoriteKind = Schema<'FavoriteKind'>;
export type AlbumSort = NonNullable<paths['/api/v1/albums']['get']['parameters']['query']>['sort'];

export type TrackSort = 'title' | 'artist' | 'album' | 'year';
export type TrackFilter = { sort: TrackSort; genre: string; year: string };

export class ApiError extends Error {
  constructor(
    public readonly status: number,
    public readonly code: string,
    message: string,
    public readonly detail: unknown,
  ) {
    super(message);
  }
}

type RequestOptions = {
  method?: 'GET' | 'PUT' | 'POST' | 'PATCH' | 'DELETE';
  body?: object;
  rawBody?: Blob | FormData;
  signal?: AbortSignal;
  keepalive?: boolean;
  checkSession?: boolean;
  account?: string;
};

const base = '/api/v1';

async function request<T>(url: string, options: RequestOptions = {}): Promise<T> {
  const method = options.method ?? 'GET';
  let response: Response;
  try {
    response = await fetch(base + url, {
      method,
      body: options.rawBody ?? (options.body === undefined ? undefined : JSON.stringify(options.body)),
      credentials: 'same-origin',
      headers: {
        ...(method !== 'GET' ? { 'X-Roomtone-Client': 'web' } : {}),
        ...(options.body ? { 'Content-Type': 'application/json' } : {}),
        ...(options.account ? { 'X-Roomtone-Account': encodeURIComponent(options.account) } : {}),
      },
      signal: options.signal,
      keepalive: options.keepalive,
    });
  } catch (error) {
    if (options.signal?.aborted) throw error;
    throw new ApiError(0, 'network', t('common.networkError'), null);
  }
  if (response.status === 204) return undefined as T;
  const detail: unknown = await response.json().catch(() => null);
  if (!response.ok) {
    const body = detail as Partial<Schema<'Problem'>> | null;
    const error = new ApiError(
      response.status,
      typeof body?.code === 'string' ? body.code : 'unexpected_response',
      typeof body?.message === 'string' ? body.message : t('common.unexpectedResponse'),
      detail,
    );
    if (response.status === 401 && options.checkSession !== false) {
      window.dispatchEvent(new CustomEvent('roomtone:session-expired', { detail: error }));
    }
    throw error;
  }
  if (detail === null) throw new ApiError(response.status, 'invalid_response', t('common.invalidResponse'), null);
  return detail as T;
}

const encode = encodeURIComponent;
const page = (offset: number, limit: number) => `offset=${offset}&limit=${limit}`;

export const api = {
  serverInfo: (signal?: AbortSignal) => request<Schema<'ServerInfo'>>('/server', { signal }),
  musicServiceStatus: (signal?: AbortSignal) => request<Schema<'MusicServiceStatus'>>('/admin/status', { signal }),
  currentSession: (signal?: AbortSignal) => request<SessionResponse>('/session', { signal, checkSession: false }),
  signIn: (body: Schema<'Login'>) => request<SessionResponse>('/session', { method: 'POST', body, checkSession: false }),
  startPairing: (account: string) => request<Schema<'PairInvitation'>>('/pairing/start', { method: 'POST', account }),
  confirmPairing: (body: Schema<'PairConfirmation'>) => request<void>('/pairing/confirm', { method: 'POST', body }),
  cancelPairing: (id: string) => request<void>('/pairing/cancel', { method: 'POST', body: { id }, keepalive: true }),
  signOut: () => request<void>('/session', { method: 'DELETE' }),
  sessions: (signal?: AbortSignal) => request<Schema<'Session'>[]>('/sessions', { signal }),
  revoke: (id: string) => request<void>(`/sessions/${encode(id)}`, { method: 'DELETE' }),
  addMusic: (file: File, account: string, playlistId?: string) => {
    const form = new FormData();
    form.set('file', file);
    return request<Schema<'ImportResult'>>(`/imports${playlistId ? `?playlistId=${encode(playlistId)}` : ''}`, {method: 'POST', rawBody: form, account});
  },
  importResult: (id: string, signal?: AbortSignal, playlistId?: string) =>
    request<Schema<'ImportResult'>>(`/imports/${encode(id)}${playlistId ? `?playlistId=${encode(playlistId)}` : ''}`, {signal}),
  importLog: (offset: number, signal?: AbortSignal) =>
    request<Schema<'ImportPage'>>(`/imports?${page(offset, 30)}`, {signal}),
  retryImport: (id: string) =>
    request<Schema<'ImportResult'>>(`/imports/${encode(id)}/retry`, {method: 'POST'}),
  home: (signal?: AbortSignal) => request<Schema<'Home'>>('/home', { signal }),
  albums: (sort: AlbumSort, offset: number, signal?: AbortSignal) =>
    request<Schema<'AlbumPage'>>(`/albums?sort=${sort}&${page(offset, 36)}`, { signal }),
  album: (id: string, signal?: AbortSignal) => request<Schema<'AlbumDetail'>>(`/albums/${encode(id)}`, { signal }),
  artists: (offset: number, signal?: AbortSignal) =>
    request<Schema<'ArtistPage'>>(`/artists?${page(offset, 36)}`, { signal }),
  artist: (id: string, signal?: AbortSignal) => request<Schema<'ArtistDetail'>>(`/artists/${encode(id)}`, { signal }),
  artistDiscovery: (id: string, signal?: AbortSignal) =>
    request<Schema<'ArtistDiscovery'>>(`/artists/${encode(id)}/discover`, { signal }),
  metadataJob: (signal?: AbortSignal) => request<{ job: Schema<'MetadataJob'> | null }>('/admin/metadata-jobs', { signal }),
  startMetadataJob: (input: Schema<'MetadataJobInput'>) =>
    request<Schema<'MetadataJob'>>('/admin/metadata-jobs', { method: 'POST', body: input }),
  stopMetadataJob: (id: string) => request<void>(`/admin/metadata-jobs/${encode(id)}`, { method: 'DELETE' }),
  findMetadata: (kind: Schema<'MetadataKind'>, query: string, artist?: string) =>
    request<Schema<'SourceMetadata'>[]>(`/admin/metadata/${kind}?${new URLSearchParams(artist ? { q: query, artist } : { q: query })}`),
  previewMetadata: (kind: Schema<'MetadataKind'>, id: string, signal?: AbortSignal) =>
    request<Schema<'SourceMetadata'>>(`/admin/metadata/${kind}/preview/${encode(id)}`, { signal }),
  saveSourceMetadata: (kind: Schema<'MetadataKind'>, id: string, externalID: string | null) =>
    request<void>(`/admin/metadata/${kind}/${encode(id)}`, externalID === null
      ? { method: 'DELETE' }
      : { method: 'PUT', body: { id: externalID } }),
  deleteTrack: (id: string) => request<void>(`/tracks/${encode(id)}`, { method: 'DELETE' }),
  track: (id: string, signal?: AbortSignal) => request<Track>(`/tracks/${encode(id)}`, { signal }),
  similar: (id: string) => request<Track[]>(`/tracks/${encode(id)}/similar`),
  mix: (kind: 'flow' | 'daily', exclude: string[] = []) => request<Track[]>(`/mixes/${kind}${exclude.length ? '?exclude=' + encode(exclude.join(',')) : ''}`),
  playSelection: (artistId?: string, signal?: AbortSignal) =>
    request<Track[]>(`/tracks/selection${artistId ? `?artistId=${encode(artistId)}` : ''}`, { signal }),
  tracks: (filter: TrackFilter, offset: number, signal?: AbortSignal) => {
    const query = new URLSearchParams({ sort: filter.sort, offset: String(offset), limit: '48' });
    if (filter.genre) query.set('genre', filter.genre);
    if (filter.year) query.set('year', filter.year);
    return request<Schema<'CatalogPage'>>(`/tracks?${query}`, { signal });
  },
  recentImports: (offset: number, signal?: AbortSignal) =>
    request<Schema<'TrackPage'>>(`/tracks/recent?${page(offset, 48)}`, { signal }),
  duplicates: (offset: number, signal?: AbortSignal) =>
    request<Schema<'DuplicatePage'>>(`/tracks/duplicates?${page(offset, 32)}`, { signal }),
  saveTrackMetadata: (id: string, body: Schema<'TrackMetadata'>) =>
    request<void>(`/tracks/${encode(id)}/metadata`, { method: 'PUT', body }),
  clearTrackMetadata: (id: string) => request<void>(`/tracks/${encode(id)}/metadata`, { method: 'DELETE' }),
  saveTrackArtwork: (id: string, rawBody: File) =>
    request<void>(`/tracks/${encode(id)}/artwork`, { method: 'PUT', rawBody }),
  clearTrackArtwork: (id: string) => request<void>(`/tracks/${encode(id)}/artwork`, { method: 'DELETE' }),
  search: (text: string, offset: number, signal?: AbortSignal) =>
    request<Schema<'Search'>>(`/search?q=${encode(text)}&${page(offset, 24)}`, { signal }),
  favorites: (signal?: AbortSignal) => request<Schema<'Collection'>>('/favorites', { signal }),
  favorite: (kind: FavoriteKind, id: string, on: boolean) =>
    request<void>(`/favorites/${kind}/${encode(id)}`, { method: on ? 'PUT' : 'DELETE' }),
  playlists: (signal?: AbortSignal) => request<Playlist[]>('/playlists', { signal }),
  playlist: (id: string, signal?: AbortSignal) => request<PlaylistDetail>(`/playlists/${encode(id)}`, { signal }),
  createPlaylist: (body: Schema<'PlaylistNew'>) => request<PlaylistDetail>('/playlists', { method: 'POST', body }),
  renamePlaylist: (id: string, body: Schema<'PlaylistRename'>) =>
    request<PlaylistDetail>(`/playlists/${encode(id)}`, { method: 'PATCH', body }),
  setPlaylistOrder: (id: string, body: Schema<'PlaylistOrder'>) =>
    request<PlaylistDetail>(`/playlists/${encode(id)}/tracks`, { method: 'PUT', body }),
  appendToPlaylist: (id: string, body: Schema<'PlaylistAppend'>) =>
    request<void>(`/playlists/${encode(id)}/tracks`, { method: 'POST', body }),
  deletePlaylist: (id: string) => request<void>(`/playlists/${encode(id)}`, { method: 'DELETE' }),
  media: (id: string, quality: Schema<'AudioQuality'>) =>
    `${base}/media/${encode(id)}${quality === 'economy' ? '?format=mp3&bitrate=96' : quality === 'compatible' ? '?format=mp3' : ''}`,
  artwork: (id: string, size: 96 | 320 | 640 | 960 = 320) => `${base}/artwork/${encode(id)}?size=${size}`,
  playback: (revision: number, account: string) => request<Playback | undefined>(`/playback?revision=${revision}`, { account }),
  savePlayback: (body: Schema<'PlaybackWrite'>, account: string) =>
    request<Playback>('/playback', { method: 'PUT', account, body: body.tracks.length > queueLimit
      ? { ...body, tracks: [], orderedTrackIds: body.tracks.map((t) => t.id) } : body }),
  savePlaybackProgress: (body: PlaybackCursor, account: string, keepalive = false) =>
    request<PlaybackProgress>('/playback', { method: 'PATCH', body, keepalive, account }),
  history: (offset: number, signal?: AbortSignal) =>
    request<Schema<'HistoryPage'>>(`/history?${page(offset, 40)}`, { signal }),
  record: (id: string, body: Schema<'ListenEvent'>, account: string, keepalive = false) =>
    request<void>(`/history/${encode(id)}`, { method: 'PUT', body, keepalive, account }),
  stats: (days: number, signal?: AbortSignal) => request<Schema<'Stats'>>(`/stats?days=${days}`, { signal }),
  settings: (signal?: AbortSignal) => request<Settings>('/settings', { signal }),
  saveSettings: (body: Schema<'SettingsChange'>) => request<Settings>('/settings', { method: 'PATCH', body }),
  users: (signal?: AbortSignal) => request<Schema<'User'>[]>('/admin/users', { signal }),
  addUser: (body: Schema<'NewUser'>) => request<Schema<'User'>>('/admin/users', { method: 'POST', body }),
  updateUser: (name: string, body: Schema<'UserChange'>) =>
    request<Schema<'User'>>(`/admin/users/${encode(name)}`, { method: 'PATCH', body }),
};

export function describe(error: unknown): string {
  const translation = error instanceof ApiError ? problemMessage(error.code) : undefined;
  if (translation) return translation;
  return error instanceof Error ? error.message : t('common.somethingWentWrongTryAgain');
}
