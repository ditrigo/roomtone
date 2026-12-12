import { locale, t } from './i18n';

export { plural } from './i18n';

export function timecode(ms: number) {
  const seconds = Math.max(0, Math.floor(ms / 1000));
  const hour = Math.floor(seconds / 3600);
  const minute = Math.floor(seconds / 60) % 60;
  const second = String(seconds % 60).padStart(2, '0');
  return hour ? `${hour}:${String(minute).padStart(2, '0')}:${second}` : `${minute}:${second}`;
}

export function timeLabel(ms: number) {
  const minutes = Math.round(ms / 60_000);
  if (ms > 0 && minutes === 0) return t('format.lessThanOneMinute');
  if (minutes < 60) return t('format.minutes', { minutes: formatNumber(minutes) });
  const hours = formatNumber(Math.floor(minutes / 60));
  const tail = minutes % 60;
  return tail ? t('format.hoursAndMinutes', { hours, minutes: formatNumber(tail) }) : t('format.hours', { hours });
}

export function formatNumber(value: number, options?: Intl.NumberFormatOptions) {
  return value.toLocaleString(locale, options);
}

let dateTime: { locale: string; formatter: Intl.DateTimeFormat } | undefined;
export function calendar(ms: number | Date) {
  if (dateTime?.locale !== locale) {
    dateTime = { locale, formatter: new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeStyle: 'short' }) };
  }
  return dateTime.formatter.format(ms);
}
