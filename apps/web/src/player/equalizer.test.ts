import { describe, expect, it } from 'vitest';
import { equalizerPreamp } from './equalizer';

describe('equalizer preamp', () => {
  it('leaves room for boosts from multiple bands', () => {
    const singleBand = equalizerPreamp(48_000, [0, 0, 12, 0, 0]);
    expect(singleBand).toBeCloseTo(10 ** (-12 / 20));
    expect(equalizerPreamp(48_000, [12, 12, 12, 12, 12])).toBeLessThan(singleBand * 0.85);
  });

  it('ignores cuts and bands above the usable sample rate when there are no boosts left', () => {
    expect(equalizerPreamp(16_000, [-12, 0, 0, 0, 12])).toBe(1);
  });
});
