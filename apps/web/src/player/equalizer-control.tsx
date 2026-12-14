import { SlidersHorizontal } from 'lucide-react';
import { useState } from 'react';
import { Button, Section } from '../components/ui';
import { t } from '../i18n';
import { usePlayer } from './context';
import { equalizerBands, equalizerPresets, flatEqualizer, type Equalizer } from './equalizer';

const presetLabels = {
  flat: 'equalizer.flat',
  bass: 'equalizer.bassBoost',
  treble: 'equalizer.trebleBoost',
  vocals: 'equalizer.vocals',
  rock: 'equalizer.rock',
  pop: 'equalizer.pop',
  electronic: 'equalizer.electronic',
  jazz: 'equalizer.jazz',
  classical: 'equalizer.classical',
} as const;

export function EqualizerControl() {
  const player = usePlayer();
  const [value, setValue] = useState(player.getEqualizer);
  const [saveFailed, setSaveFailed] = useState(false);
  const preset = equalizerPresets.find(({ gains }) => gains.every((gain, index) => gain === value.gains[index]));
  function update(next: Equalizer) {
    setSaveFailed(!player.setEqualizer(next));
    setValue(next);
  }
  return <Section title={t('equalizer.equalizer')}>
    <div className="settings-panel">
      <label className="setting-row"><SlidersHorizontal size={21} />
        <span><strong>{t('equalizer.enableEqualizer')}</strong><small>{t('equalizer.savedInThisBrowser')}</small></span>
        <input type="checkbox" role="switch" checked={value.enabled}
          onChange={(event) => update({ ...value, enabled: event.target.checked })} />
      </label>
      {value.enabled && <div className="equalizer-bands">
        <div className="equalizer-preset">
          <label htmlFor="equalizer-preset"><strong>{t('equalizer.preset')}</strong></label>
          <select id="equalizer-preset" value={preset?.id ?? 'custom'} onChange={(event) => {
            const selected = equalizerPresets.find(({ id }) => id === event.target.value);
            if (selected) update({ ...value, gains: selected.gains });
          }}>
            {!preset && <option value="custom" disabled>{t('equalizer.custom')}</option>}
            {equalizerPresets.map(({ id }) => <option key={id} value={id}>{t(presetLabels[id])}</option>)}
          </select>
        </div>
        {equalizerBands.map((frequency, index) => {
          const label = frequency < 1000 ? `${frequency} ${t('equalizer.hz')}` : `${frequency / 1000} ${t('equalizer.khz')}`;
          return <label className="equalizer-band" key={frequency}><span>{label}</span>
            <input aria-label={label} type="range" min={-12} max={12} step={1} value={value.gains[index]}
              onChange={(event) => {
                const gain = Number(event.target.value);
                update({ ...value, gains: value.gains.map((old, i) => i === index ? gain : old) });
              }} />
            <output>{value.gains[index]} {t('equalizer.db')}</output>
          </label>;
        })}
        <Button onClick={() => update({ ...flatEqualizer(), enabled: true })}>{t('equalizer.resetBands')}</Button>
      </div>}
      {saveFailed && <p className="equalizer-save-error" role="status">
        {t('equalizer.saveFailed')}
      </p>}
    </div>
  </Section>;
}
