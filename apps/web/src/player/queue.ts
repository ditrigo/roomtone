import type { Playback, Repeat, Track } from '../api';

export const queueLimit = 10_000;
export const repeatModes: Repeat[] = ['off', 'all', 'one'];

export const emptyPlayback = (): Playback => ({
  revision: 0, tracks: [], index: -1, positionMs: 0, repeat: 'off', shuffle: false, device: '', updatedAt: 0,
});

export function upcoming(index: number, length: number, repeat: Repeat, automatic: boolean) {
  if (index < 0 || length === 0) return -1;
  if (automatic && repeat === 'one') return index;
  if (index + 1 < length) return index + 1;
  return repeat === 'all' ? 0 : -1;
}

export function moveInQueue(tracks: Track[], current: number, from: number, to: number) {
  const item = tracks[from];
  if (!item || to < 0 || to >= tracks.length || from === to) return { tracks, index: current };
  const result = tracks.slice();
  result.splice(from, 1);
  result.splice(to, 0, item);
  let index = current;
  if (current === from) index = to;
  else if (from < current && to >= current) index -= 1;
  else if (from > current && to <= current) index += 1;
  return { tracks: result, index };
}

export function shuffled<T>(items: T[], random = Math.random) {
  const result = items.slice();
  for (let i = result.length - 1; i > 0; i--) {
    const j = Math.floor(random() * (i + 1));
    const a = result[i]!;
    result[i] = result[j]!;
    result[j] = a;
  }
  return result;
}

export function listenThreshold(durationMs: number) {
  return durationMs > 0 ? Math.min(30_000, Math.max(500, Math.floor(durationMs / 2))) : 30_000;
}
