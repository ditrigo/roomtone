import { useInfiniteQuery, useMutation, useQuery } from '@tanstack/react-query';
import { Clock3, Disc3, Heart, Play, Search, UserRound } from 'lucide-react';
import { useEffect, useState } from 'react';
import { Link, NavLink, useParams, useSearchParams } from 'react-router-dom';
import { api, describe } from '../api';
import type { AlbumSort } from '../api';
import { AlbumGrid, ArtistGrid, ArtistLinks, FavoriteButton, linkTo, PlaySelection, TrackList, usePlayAlbum } from '../components/collection';
import { Artwork, Button, Failure, Loading, PageTitle, Section, State } from '../components/ui';
import { CatalogHero, releaseDate, releaseType } from '../components/catalog-detail';
import { formatNumber, plural, timecode, timeLabel } from '../format';
import { usePlayback, usePlayer } from '../player/context';
import { useServerInfo } from '../server-info';

import { AddMusicLink } from './imports';
import { t } from '../i18n';
import { MetadataControls } from '../components/catalog-admin';
import { ArtistDiscovery } from '../components/artist-discovery';
import { AlbumMetadataAction } from './metadata-jobs';

function PersonalMixes() {
  const player = usePlayer();
  const play = useMutation({mutationFn: async (kind: 'daily' | 'flow') => {
    const seed = kind === 'flow' ? player.current()?.id : undefined;
    const tracks = await api.mix(kind, seed ? [seed] : []);
    if (!tracks.length) throw new Error(t('common.yourLibraryIsEmpty'));
    player.playTracks(tracks, 0, kind === 'flow' ? 'flow' : 'similar');
  }});
  return <section aria-label={t('library.madeForYou')} className="personal-mixes">
    {(['flow', 'daily'] as const).map((kind) =>
      <button key={kind} type="button" className={`mix-card mix-${kind}`} disabled={play.isPending} onClick={() => play.mutate(kind)}>
        <span className="mix-art" aria-hidden="true"><i /><i /><i /></span>
        <span className="mix-title">{kind === 'flow' ? t('library.myRadio') : t('library.dailyMix')}</span>
        <span className="mix-description">{kind === 'flow' ? t('library.similarSoundsTrackByTrack') : t('library.aNewSelectionEveryDay')}</span>
        <span className="mix-play" aria-hidden="true">{play.isPending && play.variables === kind ? <span className="mix-loading" /> : <Play size={18} fill="currentColor" />}</span>
      </button>)}
    {play.error && <p role="alert">{describe(play.error)}</p>}
  </section>;
}

function ResumeTrack() {
  const player = usePlayer();
  const { state, playing, conflict } = usePlayback();
  const track = state.tracks[state.index];
  if (!track || !state.positionMs || playing || conflict) return null;
  return <button className="resume-track" onClick={player.toggle}>
    <Artwork id={track.artworkId} url={track.artworkUrl} size={96} eager />
    <span className="featured-copy">
      <small>{t('library.resume')} · {timecode(state.positionMs)}</small>
      <strong>{track.title}</strong>
      <span>{track.artist}</span>
    </span>
    <Play size={20} fill="currentColor" />
  </button>;
}

export function HomeView({ admin }: { admin: boolean }) {
  const home = useQuery({ queryKey: ['home'], queryFn: ({ signal }) => api.home(signal) });
  const play = usePlayAlbum();
  const featured = home.data?.newAlbums[0];
  return <>
    <PageTitle title={t('common.listenNow')} action={featured && <PlaySelection />} />
    {home.isPending ? <Loading cards /> : home.error && !home.data ? (
      <Failure error={home.error} retry={() => { void home.refetch(); }} />
    ) : !featured ? (
      <State title={t('common.yourLibraryIsEmpty')} detail={admin ? t('library.uploadYourFirstAudioFilesToStart') : t('library.yourAdministratorCanAddMusicToThis')} action={admin ? <AddMusicLink /> :
        <Button onClick={() => { void home.refetch(); }}>{t('library.refreshLibrary')}</Button>} />
    ) : <>
      <ResumeTrack />
      <PersonalMixes />
      <section className="featured-album" aria-label={t('library.featuredAlbum')}>
        <Link className="featured-link" to={linkTo.album(featured.id)} title={t('common.viewAlbum')}>
          <Artwork id={featured.artworkId} url={featured.artworkUrl} size={96} eager />
          <span className="featured-copy">
            <small>{t('library.featuredAlbum')}</small>
            <strong>{featured.title}</strong>
            <span>{featured.artist}</span>
          </span>
        </Link>
        <Button className="featured-play" aria-label={t('library.playAlbum')} disabled={play.isPending || featured.trackCount === 0} onClick={() => play.mutate(featured.id)}>
          <Play size={16} fill="currentColor" /><span>{t('library.playAlbum')}</span>
        </Button>
      </section>
      {home.data?.recent.length ? <Section title={t('library.recentlyPlayed')} action={<Link className="text-link" to="/history">{t('library.viewHistory')}</Link>}>
        <TrackList tracks={home.data.recent.slice(0, 5)} />
      </Section> : null}
      {home.data.newAlbums.length > 1 && <Section title={t('library.recentlyAdded')} action={<Link className="text-link" to="/albums?sort=newest">{t('common.allAlbums')}</Link>}>
        <AlbumGrid albums={home.data.newAlbums.slice(1, 11)} />
      </Section>}
      {!home.data?.recent.length && <Section title={t('library.recentlyPlayed')}>
        <div className="inline-empty"><Clock3 size={18} /> {t('library.tracksYouListenToWillAppearHere')}</div>
      </Section>}
    </>}
  </>;
}

export function LibraryTabs() {
  return <nav className="tabs library-tabs" aria-label={t('common.library')}>
    <NavLink to="/albums">{t('common.albums')}</NavLink>
    <NavLink to="/artists">{t('common.artists')}</NavLink>
    <NavLink to="/tracks" end>{t('common.allTracks')}</NavLink>
    <NavLink to="/tracks/recent">{t('common.recentlyUploaded')}</NavLink>
    <NavLink to="/playlists">{t('common.playlists')}</NavLink>
  </nav>;
}

const sortLabels = {
  title: 'library.albumTitle', artist: 'common.artist', newest: 'library.recentlyAdded', recent: 'library.recentlyPlayed', frequent: 'library.mostPlayed',
} as const;

export function AlbumsView() {
  const [params, setParams] = useSearchParams();
  const value = params.get('sort') ?? 'title';
  const sort: AlbumSort = Object.hasOwn(sortLabels, value) ? value as keyof typeof sortLabels : 'title';
  const query = useInfiniteQuery({
    queryKey: ['albums', sort], initialPageParam: 0,
    queryFn: ({ signal, pageParam }) => api.albums(sort, pageParam, signal),
    getNextPageParam: (last, pages) => last.hasMore ? pages.reduce((n, p) => n + p.items.length, 0) : undefined,
  });
  const albums = query.data?.pages.flatMap((p) => p.items) ?? [];
  return <>
    <PageTitle title={t('common.albums')} action={<label className="select-label"><span>{t('common.sortBy')}</span>
      <select value={sort} onChange={(event) => setParams({ sort: event.target.value }, { replace: true })}>
        {Object.entries(sortLabels).map(([id, label]) => <option key={id} value={id}>{t(label)}</option>)}
      </select></label>} />
    <LibraryTabs />
    {query.isPending ? <Loading cards /> : query.error && !albums.length ? (
      <Failure error={query.error} retry={() => { void query.refetch(); }} />
    ) : albums.length ? <AlbumGrid albums={albums} /> : (
      <State title={sort === 'recent' || sort === 'frequent' ? t('library.noPlaysToShow') : t('library.noAlbumsFound')}
        detail={sort === 'recent' || sort === 'frequent' ? t('library.emptyAlbumActivity') : t('library.waitForAlbums')} />
    )}
    <More query={query} label={t('library.loadMoreAlbums')} />
  </>;
}

export function ArtistsView() {
  const query = useInfiniteQuery({
    queryKey: ['artists'], initialPageParam: 0,
    queryFn: ({ signal, pageParam }) => api.artists(pageParam, signal),
    getNextPageParam: (last, pages) => last.hasMore ? pages.reduce((n, p) => n + p.items.length, 0) : undefined,
  });
  const artists = query.data?.pages.flatMap((p) => p.items) ?? [];
  return <>
    <PageTitle title={t('common.artists')} />
    <LibraryTabs />
    {query.isPending ? <Loading cards /> : query.error && !artists.length ? <Failure error={query.error} retry={() => { void query.refetch(); }} />
      : artists.length ? <ArtistGrid artists={artists} /> : <State title={t('library.noArtistsFound')} detail={t('library.waitForArtists')} icon={<UserRound size={22} />} />}
    <More query={query} label={t('library.loadMoreArtists')} />
  </>;
}

export function AlbumView({ admin }: { admin: boolean }) {
  const { id = '' } = useParams();
  const player = usePlayer();
  const query = useQuery({ queryKey: ['album', id], queryFn: ({ signal }) => api.album(id, signal) });
  if (query.isPending) return <Loading />;
  if (query.error && !query.data) return <Failure error={query.error} retry={() => { void query.refetch(); }} />;
  const album = query.data;
  if (!album) return null;
  const source = album.sourceMetadata;
  return <>
    <CatalogHero kind="album" icon={<Disc3 size={15} />} title={album.title} item={album}
      summary={<div className="detail-byline"><ArtistLinks item={album} /><span>{plural(album.tracks.length, 'track')}
        {album.durationMs > 0 && ` · ${timeLabel(album.durationMs)}`}</span></div>}
      facts={[
        [t('common.released'), releaseDate(source?.date, album.year)],
        [t('common.genre'), album.genre],
        [t('library.releaseType'), releaseType(source?.type)],
        [t('library.label'), source?.label],
      ]}
      actions={<>
        <Button className="primary" disabled={album.tracks.length === 0} onClick={() => player.playTracks(album.tracks)}>
          <Play size={17} fill="currentColor" />{t('library.playAlbum')}
        </Button>
        <FavoriteButton kind="albums" id={album.id} title={album.title} initial={album.favorite} />
      </>}
      adminActions={admin && <><MetadataControls kind="album" id={album.id} label={album.title}
        artist={source?.artist || album.artist} value={source} /><AlbumMetadataAction album={album} /></>} />
    <Section title={t('common.tracks')}><TrackList key={album.id} numbered tracks={album.tracks} /></Section>
  </>;
}

export function ArtistView({ admin }: { admin: boolean }) {
  const { id = '' } = useParams();
  const query = useQuery({ queryKey: ['artist', id], queryFn: ({ signal }) => api.artist(id, signal) });
  const artistTracks = useQuery({ queryKey: ['tracks', 'artist', id], enabled: Boolean(id),
    queryFn: ({ signal }) => api.playSelection(id, signal) });
  const [params, setParams] = useSearchParams();
  const discovery = useServerInfo().data?.metadataDiscovery;
  const requested = params.get('view');
  const view = requested === 'albums' || requested === 'discover' && discovery ? requested : 'tracks';
  const tracksLabel = t('common.allTracks');
  const albumsLabel = t('common.albums');
  if (query.isPending) return <Loading />;
  if (query.error && !query.data) return <Failure error={query.error} retry={() => { void query.refetch(); }} />;
  const artist = query.data;
  if (!artist) return null;
  const source = artist.sourceMetadata;
  return <>
    <CatalogHero kind="artist" icon={<UserRound size={15} />} title={artist.name} item={artist}
      summary={`${plural(artistTracks.data?.length ?? artist.trackCount ?? 0, 'track')} · ${plural(artist.albumCount, 'album')}`}
      facts={[
        [t('library.sourceFanCount'), source?.fanCount == null ? undefined : formatNumber(source.fanCount)],
        [t('library.sourceAlbumCount'), source?.albumCount == null ? undefined : formatNumber(source.albumCount)],
        [t('library.country'), source?.country],
        [t('library.about'), source?.comment],
      ]}
      actions={<><PlaySelection tracks={artistTracks.data ?? []} />
        <FavoriteButton kind="artists" id={artist.id} title={artist.name} initial={artist.favorite} /></>}
      adminActions={admin && <MetadataControls kind="artist" id={artist.id} label={artist.name} value={source} />} />
    <div className="section">
      <div className="tabs" role="group" aria-label={t('library.artistDiscography')}>
        <button type="button" aria-pressed={view === 'tracks'} onClick={() => setParams({}, { replace: true })}>{tracksLabel}</button>
        <button type="button" aria-pressed={view === 'albums'} onClick={() => setParams({view: 'albums'}, { replace: true })}>{albumsLabel}</button>
        {discovery && <button type="button" aria-pressed={view === 'discover'} onClick={() => setParams({view: 'discover'}, { replace: true })}>
          {t('library.discover')}
        </button>}
      </div>
      {view === 'discover' ? <ArtistDiscovery id={id} />
        : view === 'albums' ? <section aria-label={albumsLabel}>{artist.albums.length ? <AlbumGrid albums={artist.albums} /> : <State title={t('library.noAlbumsFound')} />}</section> :
        <section aria-label={tracksLabel}>{artistTracks.isPending ? <Loading /> : artistTracks.error && !artistTracks.data ?
          <Failure error={artistTracks.error} retry={() => { void artistTracks.refetch(); }} /> : <TrackList key={id} tracks={artistTracks.data ?? []} paged catalog />}</section>}
    </div>
  </>;
}

export function SearchView() {
  const [params] = useSearchParams();
  const text = (params.get('q') ?? '').trim().slice(0, 120);
  const [debounced, typing] = useDebounce(text);
  const query = useInfiniteQuery({
    queryKey: ['search', debounced], initialPageParam: 0, enabled: debounced.length > 0,
    queryFn: ({ signal, pageParam }) => api.search(debounced, pageParam, signal),
    getNextPageParam: (last, pages) => last.hasMore ? pages.length * 24 : undefined,
  });
  const tracks = query.data?.pages.flatMap((p) => p.tracks) ?? [];
  const albums = query.data?.pages.flatMap((p) => p.albums) ?? [];
  const artists = query.data?.pages.flatMap((p) => p.artists) ?? [];
  return <>
    <PageTitle title={t('common.search')} />
    {!text ? <State title={t('library.findMusic')} detail={t('library.searchForATrackArtistOrAlbum')} icon={<Search size={23} />} />
      : typing || query.isPending ? <Loading label={t('library.searching')} />
        : query.error && !query.data ? <Failure error={query.error} retry={() => { void query.refetch(); }} />
          : !tracks.length && !albums.length && !artists.length ? <State title={t('library.noSearchResults', { query: text })} detail={t('library.tryADifferentTitleOrSpelling')} icon={<Search size={23} />} />
            : <>
              {tracks.length > 0 && <Section title={t('common.tracks')}><TrackList key={debounced} tracks={tracks} /></Section>}
              {albums.length > 0 && <Section title={t('common.albums')}><AlbumGrid albums={albums} /></Section>}
              {artists.length > 0 && <Section title={t('common.artists')}><ArtistGrid artists={artists} /></Section>}
              <More query={query} label={t('library.loadMoreResults')} />
            </>}
  </>;
}

function useDebounce(text: string) {
  const [value, setValue] = useState(text);
  useEffect(() => {
    const timer = window.setTimeout(() => setValue(text), 240);
    return () => window.clearTimeout(timer);
  }, [text]);
  return [value, text !== value] as const;
}

export function FavoritesView() {
  const query = useQuery({ queryKey: ['favorites'], queryFn: ({ signal }) => api.favorites(signal) });
  const [tab, setTab] = useState<'tracks' | 'albums' | 'artists'>('tracks');
  const collection = query.data;
  return <>
    <PageTitle title={t('common.favorites')} />
    <div className="tabs" aria-label={t('library.favoriteCategories')}>
      {(['tracks', 'albums', 'artists'] as const).map((kind) => <button key={kind} aria-pressed={kind === tab}
        onClick={() => setTab(kind)}>{{ tracks: t('common.tracks'), albums: t('common.albums'), artists: t('common.artists') }[kind]}{collection && <span>{collection[kind].length}</span>}</button>)}
    </div>
    {query.isPending ? <Loading /> : query.error && !collection ? <Failure error={query.error} retry={() => { void query.refetch(); }} />
      : !collection?.[tab].length ? <State title={t(`library.noFavorites.${tab}`)} detail={t('library.selectTheHeartOnMusicYouWant')} icon={<Heart size={22} />} />
        : tab === 'tracks' ? <TrackList tracks={collection.tracks} />
          : tab === 'albums' ? <AlbumGrid albums={collection.albums} /> : <ArtistGrid artists={collection.artists} />}
  </>;
}

export function More({ query, label }: { query: {
  hasNextPage: boolean; isFetchingNextPage: boolean; isFetchNextPageError: boolean; fetchNextPage: () => Promise<unknown>;
}; label: string }) {
  return query.hasNextPage && <div className="more-row">
    {query.isFetchNextPageError && <span className="muted" role="alert">{t('library.thisPageCouldNotBeLoaded')}</span>}
    <Button onClick={() => { void query.fetchNextPage(); }} disabled={query.isFetchingNextPage}>
      {query.isFetchingNextPage ? t('library.loading') : label}
    </Button>
  </div>;
}
