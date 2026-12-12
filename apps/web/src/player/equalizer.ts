export const equalizerBands = [60, 250, 1000, 4000, 12000] as const;
export const equalizerQ = 0.9;

export const equalizerPresets = [
  { id: 'flat', gains: [0, 0, 0, 0, 0] },
  { id: 'bass', gains: [6, 3, 0, 0, 0] },
  { id: 'treble', gains: [0, 0, 0, 3, 5] },
  { id: 'vocals', gains: [-3, -2, 2, 4, 0] },
  { id: 'rock', gains: [4, 1, -2, 3, 3] },
  { id: 'pop', gains: [-1, 2, 3, 2, -1] },
  { id: 'electronic', gains: [5, 0, -2, 1, 5] },
  { id: 'jazz', gains: [2, 1, 0, 2, 3] },
  { id: 'classical', gains: [2, 0, -1, 1, 4] },
] as const;

export type Equalizer = { enabled: boolean; gains: readonly number[] };

export function flatEqualizer(): Equalizer {
  return { enabled: false, gains: equalizerPresets[0].gains };
}

export function readEqualizer(key: string): Equalizer {
  try {
    const saved = JSON.parse(localStorage.getItem(key) ?? 'null') as Partial<Equalizer> | null;
    return {
      enabled: saved?.enabled === true,
      gains: equalizerBands.map((_, index) => {
        const gain = saved?.gains?.[index];
        return typeof gain === 'number' && Number.isFinite(gain) ? Math.min(12, Math.max(-12, gain)) : 0;
      }),
    };
  } catch {
    return flatEqualizer();
  }
}

export function isEqualizerBandSupported(frequency: number, sampleRate: number) {
  return frequency < sampleRate * 0.49;
}

const responseFrequencies = equalizerBands.flatMap((frequency, index) => {
  const next = equalizerBands[index + 1];
  return next ? Array.from({ length: 8 }, (_, step) => frequency * (next / frequency) ** (step / 8)) : [frequency];
});

export function equalizerPreamp(sampleRate: number, gains: readonly number[]) {
  if (!gains.some((gain) => gain > 0)) return 1;

  const radiansPerHz = 2 * Math.PI / sampleRate;
  const bands = equalizerBands.flatMap((frequency, index) => {
    const gain = gains[index] ?? 0;
    if (!gain || !isEqualizerBandSupported(frequency, sampleRate)) return [];
    const angle = frequency * radiansPerHz;
    const a = 10 ** (gain / 40);
    const alpha = Math.sin(angle) / (2 * equalizerQ);
    return [{ cosine: Math.cos(angle), numerator: (alpha * a) ** 2, denominator: (alpha / a) ** 2 }];
  });

  // Each band's dB response is monotone between adjacent points that include its center.
  // Sum the endpoint maxima to bound the combined boost throughout each interval.
  let peakDb = 0;
  let previous = bands.map(() => 0);
  for (const frequency of responseFrequencies) {
    if (frequency >= sampleRate / 2) break;
    const angle = frequency * radiansPerHz;
    const cosine = Math.cos(angle);
    const sineSquared = Math.sin(angle) ** 2;
    const response = bands.map((band) => {
      const difference = (cosine - band.cosine) ** 2;
      return 10 * Math.log10((difference + band.numerator * sineSquared) / (difference + band.denominator * sineSquared));
    });
    peakDb = Math.max(peakDb, response.reduce((sum, db, index) => sum + Math.max(db, previous[index] ?? 0), 0));
    previous = response;
  }
  peakDb = Math.max(peakDb, previous.reduce((sum, db) => sum + Math.max(db, 0), 0));
  return 10 ** (-peakDb / 20);
}
