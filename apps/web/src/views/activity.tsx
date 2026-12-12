import { useInfiniteQuery, useQuery } from '@tanstack/react-query';
import { Activity, ArrowDownToLine, Clock3, Headphones, Music2 } from 'lucide-react';
import { useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { api, type Schema } from '../api';
import { linkTo, TrackList } from '../components/collection';
import { Button, Failure, Loading, PageTitle, Section, State } from '../components/ui';
import { calendar, formatNumber, plural, timeLabel } from '../format';
import { More } from './library';
import { locale, t } from '../i18n';

export function HistoryView() {
  const query = useInfiniteQuery({
    queryKey: ['history'], initialPageParam: 0,
    queryFn: ({ signal, pageParam }) => api.history(pageParam, signal),
    getNextPageParam: (last, pages) => last.hasMore ? pages.reduce((n, p) => n + p.items.length, 0) : undefined,
  });
  const events = query.data?.pages.flatMap((p) => p.items) ?? [];
  return <>
    <PageTitle title={t('common.history')} description={t('activity.yourRecentlyPlayedTracks')} action={<Link className="button" to="/stats">{t('common.listeningStats')}</Link>} />
    {query.isPending ? <Loading /> : query.error && !events.length ? <Failure error={query.error} retry={() => { void query.refetch(); }} />
      : events.length ? <TrackList tracks={events.map((event) => event.track)} metadata={(index) => {
        const item = events[index];
        return item && <time dateTime={new Date(item.playedAt).toISOString()}>{calendar(item.playedAt)}</time>;
      }} /> : <State title={t('activity.nothingPlayedYet')} detail={t('activity.tracksWillAppearHereOnceYouStart')} icon={<Clock3 size={23} />} />}
    <More query={query} label={t('activity.loadMoreHistory')} />
  </>;
}

export function StatsView() {
  const [days, setDays] = useState(30);
  const query = useQuery({ queryKey: ['stats', days], queryFn: ({ signal }) => api.stats(days, signal) });
  const stats = query.data;
  return <>
    <PageTitle title={t('common.listeningStats')} action={<label className="select-label"><span>{t('activity.period')}</span>
      <select value={days} onChange={(event) => setDays(Number(event.target.value))}>
        <option value={7}>{t('activity.last7Days')}</option><option value={30}>{t('activity.last30Days')}</option><option value={90}>{t('activity.last90Days')}</option>
      </select></label>} />
    {query.isPending ? <Loading /> : query.error && !stats ? <Failure error={query.error} retry={() => { void query.refetch(); }} />
      : stats && <>
        <div className="stats-cards">
          <div><Headphones size={22} /><strong>{timeLabel(stats.listenedMs)}</strong><span>{t('activity.listeningTime')}</span></div>
          <div><Activity size={22} /><strong>{formatNumber(stats.plays)}</strong><span>{t('activity.plays')}</span></div>
          <div><Music2 size={22} /><strong>{formatNumber(stats.trackCount)}</strong><span>{t('activity.uniqueTracks')}</span></div>
          <div title={t('activity.audioTrafficDescription')}><ArrowDownToLine size={22} /><strong>{audioVolume(stats.audioBytes ?? 0)}</strong><span>{t('activity.audioTraffic')}</span></div>
        </div>
        {stats.plays === 0 ? <State title={t('activity.noListeningActivityInThisPeriod')} detail={t('activity.playSomeMusicOrSelectALonger')} />
          : <>
            <Section title={t('activity.dailyActivity')}>
              <DailyActivity key={days} daily={stats.daily} />
            </Section>
            <div className="stats-detail">
              <Section title={t('activity.topTracks')}><TrackList tracks={stats.topTracks.map((track) => track.track)}
                metadata={(index) => plural(stats.topTracks[index]?.plays ?? 0, 'play')} /></Section>
              <Section title={t('activity.topArtists')}><ol className="ranked-list">{stats.topArtists.map((artist, index) => <li key={`${artist.id}-${artist.name}`}>
                <span className="rank">{String(index + 1).padStart(2, '0')}</span>
                {artist.id ? <Link to={linkTo.artist(artist.id)}>{artist.name}</Link> : <strong>{artist.name || t('common.unknownArtist')}</strong>}
                <span className="muted">{plural(artist.plays, 'play')}</span>
              </li>)}</ol></Section>
            </div>
          </>}
      </>}
    {query.error && stats && <div className="more-row"><Button onClick={() => { void query.refetch(); }}>{t('activity.refreshStatistics')}</Button></div>}
  </>;
}


function audioVolume(bytes: number) {
  const size = bytes >= 1000 ** 3 ? bytes / 1000 ** 3 : bytes / 1000 ** 2;
  const unit = bytes >= 1000 ** 3 ? t('activity.gb') : t('activity.mb');
  return `${formatNumber(size, { maximumFractionDigits: 1 })} ${unit}`;
}

function DailyActivity({ daily }: { daily: Schema<'Stats'>['daily'] }) {
  const dayLabel = useMemo(() => new Intl.DateTimeFormat(locale, { month: 'short', day: 'numeric', timeZone: 'UTC' }), []);
  const shortNumber = useMemo(() => new Intl.NumberFormat(locale, { notation: 'compact', maximumFractionDigits: 1 }), []);
  const [metric, setMetric] = useState<'plays' | 'time'>('plays');
  const [selected, setSelected] = useState<number | null>(null);
  if (!daily.length) return null;
  const values = daily.map((day) => metric === 'plays' ? day.plays : day.listenedMs / 60_000);
  const max = Math.max(1, ...values);
  const magnitude = 10 ** Math.floor(Math.log10(max));
  const step = Math.max(1, magnitude * (max / magnitude > 4 ? 2 : 1));
  const top = Math.ceil(max / (step * 2)) * (step * 2);
  const active = selected ?? daily.reduce((latest, item, i) => item.plays > 0 ? i : latest, 0);
  const index = Math.max(0, active);
  const day = daily[index]!;
  const summary = (i: number) => {
    const item = daily[i]!;
    return `${dayLabel.format(new Date(item.date))} · ${plural(item.plays, 'play')} · ${timeLabel(item.listenedMs)}`;
  };
  return <div className="chart-panel daily-chart">
    <div className="daily-chart-header">
      <div className="daily-chart-reading" aria-live="polite">
        <time dateTime={day.date}>{dayLabel.format(new Date(day.date))}</time>
        <strong>{metric === 'plays' ? plural(day.plays, 'play') : timeLabel(day.listenedMs)}</strong>
        <span>{metric === 'plays' ? timeLabel(day.listenedMs) : plural(day.plays, 'play')}</span>
      </div>
      <div className="daily-chart-switch" role="group" aria-label={t('activity.chartMetric')}>
        <button type="button" aria-pressed={metric === 'plays'} onClick={() => setMetric('plays')}>{t('activity.plays')}</button>
        <button type="button" aria-pressed={metric === 'time'} onClick={() => setMetric('time')}>{t('activity.time')}</button>
      </div>
    </div>
    <div className="daily-chart-plot">
      <div className="daily-chart-axis" aria-hidden="true">
        <span>{shortNumber.format(top)}{metric === 'time' ? t('activity.min') : ''}</span>
        {top > 1 && <span>{shortNumber.format(top / 2)}</span>}<span>0</span>
      </div>
      <div className="daily-chart-bars" role="group" aria-label={t('activity.chooseADay')}>
        {values.map((value, i) => <button key={daily[i]!.date} type="button" aria-label={summary(i)}
          aria-pressed={index === i} tabIndex={index === i ? 0 : -1} onClick={() => setSelected(i)}
          onKeyDown={(event) => {
            if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return;
            event.preventDefault();
            const next = event.key === 'Home' ? 0 : event.key === 'End' ? daily.length - 1
              : Math.min(daily.length - 1, Math.max(0, i + (event.key === 'ArrowLeft' ? -1 : 1)));
            setSelected(next);
            (event.currentTarget.parentElement?.children[next] as HTMLButtonElement | undefined)?.focus();
          }}>
          <span style={{ height: `max(2px, ${(100 * value) / top}%)` }} />
        </button>)}
      </div>
    </div>
    <div className="chart-legend"><span>{dayLabel.format(new Date(daily[0]!.date))}</span><span>{dayLabel.format(new Date(daily.at(-1)!.date))} · UTC</span></div>
  </div>;
}
