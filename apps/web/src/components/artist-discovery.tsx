import { useQuery } from '@tanstack/react-query';
import { ExternalLink, Play } from 'lucide-react';
import { Link } from 'react-router-dom';
import { api } from '../api';
import { timecode } from '../format';
import { t } from '../i18n';
import { usePlayer } from '../player/context';
import { linkTo } from './collection';
import { Artwork, Button, Failure, IconButton, Loading, Section, State } from './ui';

export function ArtistDiscovery({ id }: { id: string }) {
  const player = usePlayer();
  const query = useQuery({
    queryKey: ['artist-discovery', id],
    queryFn: ({ signal }) => api.artistDiscovery(id, signal),
    staleTime: 2 * 60_000,
    retry: false,
  });
  if (query.isPending) return <Loading />;
  if (!query.data) return <Failure error={query.error} retry={() => { void query.refetch(); }} />;
  const { topTracks, relatedArtists, incomplete } = query.data;
  const available = topTracks.flatMap((item) => item.track ? [item.track] : []);
  if (!topTracks.length && !relatedArtists.length && !incomplete) {
    return <State title={t('discovery.noRecommendationsForThisArtistYet')} />;
  }
  return <>
    {!!topTracks.length && <Section title={t('discovery.popularTracks')}>
      <ul className="discovery-tracks">{topTracks.map(({ source, track }) =>
        <li key={source.id}>
          <Artwork id={track?.artworkId} url={track?.artworkUrl || source.imageUrl} size={96} />
          <span>
            {track ? <Link className="discovery-title" to={`/tracks/${encodeURIComponent(track.id)}`}>{track.title}</Link>
              : <strong className="discovery-title">{source.title}</strong>}
            <small className="muted">{[track?.artist || source.artist, track?.album || source.album].filter(Boolean).join(' · ')}</small>
          </span>
          {source.durationMs ? <time>{timecode(track?.durationMs ?? source.durationMs)}</time> : null}
          {track ? <IconButton label={t('common.playTitle', { title: track.title })} onClick={() => {
            player.playTracks(available, available.findIndex((entry) => entry.id === track.id));
          }}><Play size={16} fill="currentColor" /></IconButton>
            : source.sourceUrl && <a className="icon-button" href={source.sourceUrl}
              aria-label={t('discovery.openSourceRecord', { title: source.title })}
              target="_blank" rel="noreferrer"><ExternalLink size={16} /></a>}
        </li>)}</ul>
    </Section>}
    {!!relatedArtists.length && <Section title={t('discovery.similarArtists')}>
      <div className="card-grid">{relatedArtists.map(({ source, artist }) => {
        const name = artist?.name || source.title;
        const content = <>
          <Artwork id={artist?.artworkId} url={artist?.artworkUrl || source.imageUrl} className="circle" />
          <span className="card-title ellipsis" title={name}>{name}</span>
          {!artist && source.sourceUrl && <span className="card-meta">{source.provider} <ExternalLink size={11} /></span>}
        </>;
        return <article className="library-card artist-card" key={source.id}>{artist
          ? <Link to={linkTo.artist(artist.id)}>{content}</Link>
          : source.sourceUrl ? <a href={source.sourceUrl} target="_blank" rel="noreferrer">{content}</a> : <div>{content}</div>}
        </article>;
      })}</div>
    </Section>}
    {incomplete && <div className="more-row">
      <p className="muted">{t('discovery.partialRecommendations')}</p>
      <Button disabled={query.isFetching} onClick={() => { void query.refetch(); }}>{t('common.tryAgain')}</Button>
    </div>}
  </>;
}
