import { ChevronDown, ChevronUp, ListMusic, LoaderCircle, Pause, Play, Repeat, Repeat1, Shuffle, SkipBack, SkipForward, Volume2, VolumeX, X } from 'lucide-react';
import { useState } from 'react';
import { FavoriteButton, TrackRange } from '../components/collection';
import { Artwork, Button, IconButton, Modal, State } from '../components/ui';
import { plural, timecode } from '../format';
import { t } from '../i18n';
import { usePlayback, usePlayer } from './context';
import { upcoming } from './queue';

function Transport({ expanded = false }: { expanded?: boolean }) {
  const player = usePlayer();
  const { state, playing, buffering } = usePlayback();
  const next = upcoming(state.index, state.tracks.length, state.repeat, false);
  return <div className={`transport ${expanded ? 'expanded-transport' : ''}`}>
    <IconButton className={`mode-control ${state.shuffle ? 'is-on' : ''}`} label={t('player.shuffle')} aria-pressed={state.shuffle} onClick={player.toggleShuffle}><Shuffle size={17} /></IconButton>
    <IconButton className="previous-control" label={t('player.previousTrack')} onClick={player.previous} disabled={state.index < 0}><SkipBack size={19} fill="currentColor" /></IconButton>
    <IconButton className="play-button" label={playing ? t('player.pause') : t('common.play')} onClick={player.toggle} disabled={state.index < 0}>
      {buffering ? <LoaderCircle className="rotating" size={22} /> : playing ? <Pause size={22} fill="currentColor" /> : <Play size={21} fill="currentColor" />}
    </IconButton>
    <IconButton label={t('player.nextTrack')} onClick={player.next} disabled={next < 0}><SkipForward size={19} fill="currentColor" /></IconButton>
    <IconButton className={`mode-control ${state.repeat !== 'off' ? 'is-on' : ''}`}
      label={t(`player.repeat.${state.repeat}`)} onClick={player.cycleRepeat}>
      {state.repeat === 'one' ? <Repeat1 size={18} /> : <Repeat size={18} />}
    </IconButton>
  </div>;
}

function Seek() {
  const player = usePlayer();
  const { state, durationMs } = usePlayback();
  const position = Math.min(state.positionMs, durationMs);
  return <div className="seek-row">
    <span aria-hidden="true">{timecode(position)}</span>
    <div className="range-stack">
      <progress max={Math.max(1, durationMs)} value={position} aria-hidden="true" />
      <input aria-label={t('player.playbackPosition')} aria-valuetext={t('player.positionOfDuration', {
        position: timecode(position), duration: timecode(durationMs),
      })}
        type="range" min={0} max={Math.max(1, durationMs)} step={50} value={position}
        disabled={!durationMs || state.index < 0} onChange={(event) => player.seek(Number(event.target.value))} />
    </div>
    <span aria-hidden="true">{timecode(durationMs)}</span>
  </div>;
}

function SyncStatus() {
  const player = usePlayer();
  const { conflict, syncError, storageError } = usePlayback();
  if (conflict) return <div className="sync-status" role="status">
    <strong>{conflict.device ? t('player.queueUpdatedOn', { device: conflict.device })
      : t('player.queueUpdatedOnAnotherDevice')}</strong>
    <div>
      <Button onClick={player.loadRemote}>{t('player.loadThatQueue')}</Button>
      <Button onClick={player.keepLocal}>{t('player.keepThisQueue')}</Button>
    </div>
  </div>;
  if (storageError) return <p className="sync-status muted" role="status">{storageError}</p>;
  return syncError ? <p className="sync-status muted" role="status">{syncError} {t('player.changesAreSavedOnThisDevice')}</p> : null;
}

function QueueDialog({ close }: { close: () => void }) {
  const player = usePlayer();
  const { state } = usePlayback();
  const size = 60;
  const [start, setStart] = useState(() => Math.floor(Math.max(0, state.index) / size) * size);
  const first = Math.min(start, Math.floor(Math.max(0, state.tracks.length - 1) / size) * size);
  return <Modal title={t('player.playQueue')} onClose={close} className="queue-dialog">
    <SyncStatus />
    {!state.tracks.length ? <State title={t('player.yourQueueIsEmpty')}
      detail={t('player.playAnAlbumOrAddATrack')} icon={<ListMusic size={24} />} /> : <>
      <div className="queue-summary"><span>{plural(state.tracks.length, 'queueTrack')}</span>
        <Button className="text-button" onClick={() => player.clearQueue()}>{t('player.clearQueue')}</Button></div>
      <TrackRange start={first} size={size} total={state.tracks.length} onChange={setStart} />
      <ol className="queue-list" start={first + 1}>{state.tracks.slice(first, first + size).map((track, offset) => {
        const index = first + offset;
        return <li key={`${index}-${track.id}`} className={index === state.index ? 'selected-queue' : ''}>
          <button className="queue-track" aria-current={index === state.index || undefined} onClick={() => player.playAt(index)}>
            <Artwork id={track.artworkId} url={track.artworkUrl} size={96} /><span><strong className="ellipsis">{track.title}</strong><small className="ellipsis">{track.artist}</small></span>
          </button>
          <IconButton label={t('player.moveTrackUp', { title: track.title })} disabled={!index} onClick={() => player.move(index, index - 1)}><ChevronUp size={17} /></IconButton>
          <IconButton label={t('player.moveTrackDown', { title: track.title })} disabled={index === state.tracks.length - 1} onClick={() => player.move(index, index + 1)}><ChevronDown size={17} /></IconButton>
          <IconButton label={t('player.removeTrack', { title: track.title })} onClick={() => player.remove(index)}><X size={17} /></IconButton>
        </li>;
      })}</ol>
    </>}
  </Modal>;
}

export function PlayerBar() {
  const player = usePlayer();
  const { state, volume, error, conflict } = usePlayback();
  const [panel, setPanel] = useState<'queue' | 'now' | null>(null);
  const track = state.tracks[state.index];
  return <>
    <section className={state.tracks.length ? "player-bar" : "player-bar empty-player"} aria-label={t('player.musicPlayer')}>
      <div className="mini-current">
        <button className="mini-title" disabled={!track} aria-label={t('player.openNowPlaying')} onClick={() => setPanel('now')}>
          <Artwork id={track?.artworkId} url={track?.artworkUrl} size={96} />
          <span><strong className="ellipsis">{track?.title ?? t('player.nothingPlaying')}</strong><small className="ellipsis">{track?.artist ?? t('player.chooseATrackToStart')}</small></span>
        </button>
        {track && <FavoriteButton kind="tracks" id={track.id} title={track.title} initial={track.favorite} />}
      </div>
      <div className="mini-controls">
        <Transport />
        <Seek />
        {error && <p className="player-error" role="alert">{error}</p>}
      </div>
      <div className="right-controls">
        <IconButton className={conflict ? 'is-on' : ''} label={conflict ? t('player.openQueueSyncConflict') : t('player.openQueue')} onClick={() => setPanel('queue')}><ListMusic size={22} /></IconButton>
        <div className="volume-bar">
          <IconButton label={volume ? t('player.mute') : t('player.unmute')} onClick={() => player.setVolume(volume ? 0 : 0.8)}>
            {volume ? <Volume2 size={20} /> : <VolumeX size={20} />}
          </IconButton>
          <input aria-label={t('player.volume')} type="range" min={0} max={1} step={0.01} value={volume} onChange={(event) => player.setVolume(Number(event.target.value))} />
        </div>
      </div>
    </section>
    {panel === 'queue' && <QueueDialog close={() => setPanel(null)} />}
    {panel === 'now' && track && <Modal title={t('player.nowPlaying')} className="now-dialog" onClose={() => setPanel(null)}>
      <Artwork id={track.artworkId} url={track.artworkUrl} size={960} eager />
      <div className="now-title"><div><h3>{track.title}</h3><p>{track.artist} · {track.album}</p></div>
        <FavoriteButton kind="tracks" id={track.id} title={track.title} initial={track.favorite} />
      </div>
      <Seek /><Transport expanded />
      {error && <p className="form-error" role="alert">{error}</p>}
      <SyncStatus />
      <Button className="queue-link" onClick={() => setPanel('queue')}><ListMusic size={18} />{t('player.openQueue')}</Button>
    </Modal>}
  </>;
}
