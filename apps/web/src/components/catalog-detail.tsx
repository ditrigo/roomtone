import { ExternalLink } from 'lucide-react';
import type { ReactNode } from 'react';
import type { Schema } from '../api';
import { locale, t } from '../i18n';
import { Artwork } from './ui';

type Fact = [label: string, value: ReactNode];

export function CatalogHero({ kind, icon, title, item, summary, facts = [], actions, adminActions }: {
  kind: Schema<'MetadataKind'>; icon: ReactNode; title: string;
  item: { artworkId: string; artworkUrl?: string; sourceMetadata?: Schema<'SourceMetadata'> };
  summary: ReactNode; facts?: Fact[]; actions: ReactNode; adminActions?: ReactNode;
}) {
  const { sourceMetadata: source } = item;
  const subtitle = { track: t('catalog.track'), album: t('common.album'), artist: t('common.artist') };
  const visibleFacts = facts.filter(([, value]) => value != null && value !== '' && value !== false);
  return <header className="detail-hero catalog-detail">
    <Artwork id={item.artworkId} url={item.artworkUrl} size={640} className={kind === 'artist' ? 'circle' : ''} eager />
    <div className="detail-info">
      <p className="eyebrow">{icon}{subtitle[kind]}</p>
      <h1>{title}</h1>
      <div className="detail-meta">{summary}</div>
    </div>
    {(visibleFacts.length > 0 || source?.sourceUrl?.startsWith('https://')) && <div className="detail-metadata">
      {visibleFacts.length > 0 && <dl className="detail-facts">
        {visibleFacts.map(([label, value]) => <div key={label}><dt>{label}</dt><dd>{value}</dd></div>)}
      </dl>}
      {source?.sourceUrl?.startsWith('https://') && <a className="detail-source" href={source.sourceUrl}
        target="_blank" rel="noreferrer" aria-label={t('catalog.openSourceRecord')}>
        {source.provider ?? t('catalog.openSourceRecord')} <ExternalLink size={12} />
      </a>}
    </div>}
    <div className="catalog-detail-actions detail-actions">
      <div className="detail-listener-actions">{actions}</div>
      {adminActions && <div className="detail-admin-actions" role="group" aria-label={t('catalog.catalogManagement')}>
        {adminActions}
      </div>}
    </div>
  </header>;
}

export function releaseDate(date?: string, fallback?: number) {
  if (date && /^\d{4}(?:-\d{2}(?:-\d{2})?)?$/.test(date) && Number(date.slice(0, 4)) > 0) {
    if (date.length === 4) return date;
    const value = new Date(date);
    if (!Number.isNaN(value.valueOf())) {
      return new Intl.DateTimeFormat(locale, { year: 'numeric', month: 'long',
        day: date.length === 10 ? 'numeric' : undefined, timeZone: 'UTC' }).format(value);
    }
  }
  return fallback || undefined;
}

export function releaseType(type?: string) {
  switch (type) {
    case 'album': return t('common.album');
    case 'single': return t('catalog.single');
    case 'ep': return 'EP';
    case 'compile':
    case 'compilation': return t('catalog.compilation');
    default: return type;
  }
}
