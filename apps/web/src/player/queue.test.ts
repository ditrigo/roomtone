import { describe, expect, it } from 'vitest';
import type { Track } from '../api';
import { listenThreshold, moveInQueue, shuffled, upcoming } from './queue';

function track(id: string): Track {
  return {
    id, title: id, artist: '', artistId: '', album: '', albumId: '', artworkId: '',
    durationMs: 20_000, number: 0, disc: 0, format: 'flac', mime: 'audio/flac', bitRate: 512, favorite: false,
  };
}

describe('queue', () => {
  it('wraps only with repeat-all and repeats the current item only after an automatic transition', () => {
    expect(upcoming(1, 2, 'off', true)).toBe(-1);
    expect(upcoming(1, 2, 'all', false)).toBe(0);
    expect(upcoming(0, 2, 'one', true)).toBe(0);
    expect(upcoming(0, 2, 'one', false)).toBe(1);
  });

  it('keeps the highlighted queue occurrence when duplicates are moved', () => {
    const tracks = ['a', 'b', 'a'].map(track);
    const moved = moveInQueue(tracks, 2, 0, 2);
    expect(moved.index).toBe(1);
    expect(moved.tracks.map((t) => t.id)).toEqual(['b', 'a', 'a']);
    expect(tracks.map((t) => t.id)).toEqual(['a', 'b', 'a']);
  });

  it('shuffles every item and applies the same listen threshold as the API', () => {
    expect(shuffled([1, 2, 3, 4], () => 0)).toEqual([2, 3, 4, 1]);
    expect(listenThreshold(24_000)).toBe(12_000);
    expect(listenThreshold(240_000)).toBe(30_000);
    expect(listenThreshold(0)).toBe(30_000);
  });
});
