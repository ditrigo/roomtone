import { ApiError, api, describe } from '../api';
import type { Playback, Schema, Track } from '../api';
import { t } from '../i18n';
import { ListenDelivery, saveQueue } from './playback-sync';
import type { ListenDraft } from './listen-outbox';
import { emptyPlayback, listenThreshold, moveInQueue, queueLimit, repeatModes, shuffled, upcoming } from './queue';

import { equalizerBands, equalizerPreamp, equalizerQ, isEqualizerBandSupported, readEqualizer, type Equalizer } from './equalizer';

type LocalState = { state: Playback; dirty: boolean; queueDirty: boolean; volume: number; listens: ListenDraft[] };
type AudioQuality = Schema<'AudioQuality'>;

export type PlayerSnapshot = {
  state: Playback;
  playing: boolean;
  buffering: boolean;
  durationMs: number;
  volume: number;
  saveData: boolean;
  error: string;
  syncError: string;
  storageError: string;
  conflict: Playback | null;
};

function readLocal(key: string): LocalState {
  try {
    const text = localStorage.getItem(key);
    if (text) {
      const value = JSON.parse(text) as Partial<LocalState>;
      if (value.state && Array.isArray(value.state.tracks) && typeof value.state.revision === 'number') {
        return {
          state: value.state, dirty: value.dirty === true, volume: value.volume ?? 0.8,
          queueDirty: value.queueDirty ?? value.dirty === true,
          listens: Array.isArray(value.listens) ? value.listens : [],
        };
      }
    }
  } catch { /* local storage may be unavailable */ }
  return { state: emptyPlayback(), dirty: false, queueDirty: false, volume: 0.8, listens: [] };
}

export class Player {
  private audio = new Audio();
  private context?: AudioContext;
  private gain?: GainNode;
  private equalizer: Equalizer;
  private equalizerFilters: { filter: BiquadFilterNode; index: number }[] = [];
  private equalizerInput?: GainNode;
  private crossfade = false;
  private overlap?: { audio: HTMLAudioElement; gain?: GainNode; id: string; index: number; duration: number; started: boolean; compatible: boolean };
  private fadeFailed = false;
  private flowToken?: symbol;
  private fetchingFlow = false;
  private nextFlowAttempt = 0;
  private readonly key: string;
  private readonly dataSaverKey: string;
  private readonly subscribers = new Set<() => void>();
  private snapshot: PlayerSnapshot;
  private dirty: boolean;
  private queueDirty: boolean;
  private queueEpoch = 0;
  private isSaving = false;
  private isReading = false;
  private epoch = 0;
  private active = false;
  private wifiQuality: AudioQuality = 'original';
  private mobileQuality: AudioQuality = 'original';
  private compatible = false;
  private resumeAt = 0;
  private draft?: ListenDraft;
  private lastQueuedMs = 0;
  private readonly delivery: ListenDelivery;
  private lastSample?: { at: number; position: number };
  private lastStored = 0;

  constructor(private readonly username: string) {
    this.key = `roomtone:player:v1:${username}`;
    this.dataSaverKey = `${this.key}:save-data`;
    this.equalizer = readEqualizer(`${this.key}:eq`);
    const saved = readLocal(this.key);
    let saveData = false;
    try { saveData = localStorage.getItem(this.dataSaverKey) === 'true'; }
    catch { /* local storage may be unavailable */ }
    this.snapshot = {
      state: saved.state, playing: false, buffering: false, durationMs: 0,
      volume: Math.min(1, Math.max(0, saved.volume)), saveData, error: '', syncError: '', storageError: '', conflict: null,
    };
    this.dirty = saved.dirty;
    this.queueDirty = saved.queueDirty;
    this.delivery = new ListenDelivery(username, saved.listens, () => this.active, () => this.persist());
    this.audio.volume = this.snapshot.volume;
  }

  subscribe = (listener: () => void) => {
    this.subscribers.add(listener);
    return () => this.subscribers.delete(listener);
  };

  getSnapshot = () => this.snapshot;
  getTrackID = () => this.current()?.id ?? '';

  current = () => this.snapshot.state.tracks[this.snapshot.state.index];

  private publish(update: Partial<PlayerSnapshot>) {
    this.snapshot = { ...this.snapshot, ...update };
    for (const listener of this.subscribers) listener();
  }

  private persist() {
    try {
      const { state, volume } = this.snapshot;
      const packet: LocalState = { state, volume, dirty: this.dirty, queueDirty: this.queueDirty, listens: this.delivery.fallback };
      localStorage.setItem(this.key, JSON.stringify(packet));
      if (this.snapshot.storageError) this.publish({ storageError: '' });
    } catch {
      if (!this.snapshot.storageError) this.publish({
        storageError: t('player.couldNotSaveChangesOnThisDevice'),
      });
    }
    this.lastStored = Date.now();
  }

  private change(update: Partial<Playback>, immediate = true) {
    ++this.epoch;
    this.dirty = true;
    if (update.tracks && update.tracks !== this.snapshot.state.tracks) {
      this.queueDirty = true;
      ++this.queueEpoch;
    }
    this.publish({ state: { ...this.snapshot.state, ...update } });
    if (immediate) {
      this.persist();
      void this.sync();
    } else if (Date.now() - this.lastStored > 3500) {
      this.persist();
    }
  }

  private bindAudio(audio: HTMLAudioElement, add: boolean) {
    const handlers: [keyof HTMLMediaElementEventMap, () => void][] = [
      ['loadedmetadata', this.onMetadata], ['durationchange', this.onDuration],
      ['playing', this.onPlaying], ['waiting', this.onWaiting], ['pause', this.onPause],
      ['ended', this.onEnded], ['timeupdate', this.onTime], ['seeking', this.resetSample],
      ['seeked', this.onSeeked], ['error', this.onError],
    ];
    for (const [name, listener] of handlers) {
      if (add) audio.addEventListener(name, listener); else audio.removeEventListener(name, listener);
    }
  }

  connect() {
    this.active = true;
    this.bindAudio(this.audio, true);
    const transitionTimer = window.setInterval(this.transitionTick, 80);
    window.addEventListener('online', this.onOnline);
    window.addEventListener('pagehide', this.onPageHide);
    document.addEventListener('visibilitychange', this.onVisibility);
    this.bindMediaSession();
    this.load(this.snapshot.state.positionMs, false);
    void this.pull();
    const writeInterval = window.setInterval(this.onOnline, 5500);
    const readInterval = window.setInterval(() => { void this.pull(); }, 12_000);

    return () => {
      this.rememberListen();
      this.active = false;
      window.clearInterval(writeInterval);
      window.clearInterval(readInterval);
      window.removeEventListener('online', this.onOnline);
      window.removeEventListener('pagehide', this.onPageHide);
      document.removeEventListener('visibilitychange', this.onVisibility);
      window.clearInterval(transitionTimer);
      this.cancelOverlap();
      this.flowToken = undefined;
      this.bindAudio(this.audio, false);
      this.audio.pause();
      this.audio.removeAttribute('src');
      this.audio.load();
      this.persist();
      this.clearMediaSession();
      queueMicrotask(() => {
        if (this.active || !this.context) return;
        void this.context.close().catch(() => undefined);
        this.gain = undefined;
        this.equalizerInput = undefined;
        this.equalizerFilters = [];
        this.context = undefined;
        this.audio = new Audio();
        this.audio.volume = this.snapshot.volume;
      });
    };
  }

  getEqualizer = () => this.equalizer;

  setEqualizer(value: Equalizer) {
    this.equalizer = value;
    const context = this.context;
    if (value.enabled && context && !this.equalizerInput) {
      const output = this.audioOutput(context);
      for (const gain of [this.gain, this.overlap?.gain]) {
        if (!gain) continue;
        gain.disconnect(context.destination);
        gain.connect(output);
      }
    }
    if (value.enabled && !this.audio.paused) this.connectSound();
    if (this.context?.state === 'suspended' && !this.audio.paused) void this.context.resume().catch(() => undefined);
    this.updateEqualizer();
    try {
      localStorage.setItem(`${this.key}:eq`, JSON.stringify(value));
      return true;
    } catch {
      return false;
    }
  }

  private audioOutput(context: AudioContext): AudioNode {
    if (!this.equalizer.enabled && !this.equalizerInput) return context.destination;
    if (!this.equalizerInput) {
      this.equalizerInput = context.createGain();
      this.equalizerFilters = equalizerBands.flatMap((frequency, index) => {
        if (!isEqualizerBandSupported(frequency, context.sampleRate)) return [];
        const filter = context.createBiquadFilter();
        filter.type = 'peaking';
        filter.frequency.value = frequency;
        filter.Q.value = equalizerQ;
        return [{ filter, index }];
      });
      let previous: AudioNode = this.equalizerInput;
      for (const { filter } of this.equalizerFilters) {
        previous.connect(filter);
        previous = filter;
      }
      previous.connect(context.destination);
      this.updateEqualizer();
    }
    return this.equalizerInput;
  }

  private updateEqualizer() {
    if (!this.context || !this.equalizerInput) return;
    const time = this.context.currentTime;
    const { enabled, gains } = this.equalizer;
    this.equalizerInput.gain.setTargetAtTime(enabled ? equalizerPreamp(this.context.sampleRate, gains) : 1, time, 0.015);
    for (const { filter, index } of this.equalizerFilters) {
      filter.gain.setTargetAtTime(enabled ? (gains[index] ?? 0) : 0, time, 0.015);
    }
  }

  private connectSound() {
    if (this.gain || typeof AudioContext === 'undefined') return;
    this.context ??= new AudioContext();
    this.gain = this.context.createGain();
    this.gain.gain.value = this.linearGain();
    this.context.createMediaElementSource(this.audio).connect(this.gain).connect(this.audioOutput(this.context));
  }

  setQuality(wifi: AudioQuality, mobile: AudioQuality) {
    if (wifi === this.wifiQuality && mobile === this.mobileQuality) return;
    this.wifiQuality = wifi;
    this.mobileQuality = mobile;
    this.refreshPausedSource();
  }

  setSaveData(enabled: boolean) {
    this.publish({ saveData: enabled });
    this.refreshPausedSource();
    try { localStorage.setItem(this.dataSaverKey, String(enabled)); }
    catch { this.publish({ storageError: t('player.dataSaverCouldNotBeSavedIn') }); }
  }

  private refreshPausedSource() {
    const track = this.current();
    if (track && this.audio.hasAttribute('src') && this.audio.paused && !this.snapshot.buffering &&
        new URL(api.media(track.id, this.trackQuality(track)), window.location.href).href !== this.audio.src) {
      this.load(this.snapshot.state.positionMs, false, true);
    }
  }

  private trackQuality(track: Track, forceCompatible = false): AudioQuality {
    const connection = (navigator as Navigator & { connection?: { type?: string; saveData?: boolean } }).connection;
    if (this.snapshot.saveData || connection?.saveData) return 'economy';
    const quality = connection?.type === 'cellular' ? this.mobileQuality : this.wifiQuality;
    if (quality !== 'original') return quality;
    return forceCompatible || (track.mime && !this.audio.canPlayType(track.mime) && track.format.toLowerCase() !== 'mp3')
      ? 'compatible' : 'original';
  }

  playTracks(tracks: Track[], start = 0, mode: 'queue' | 'catalog' | 'similar' | 'flow' = 'queue') {
    const selected = tracks[start];
    if (!selected) return;
    this.rememberListen();
    if (mode !== 'catalog' && tracks.length > queueLimit) {
      this.publish({ error: t('player.theQueueCanHoldUpTo10') });
      return;
    }
    let next = tracks;
    let index = start;
    this.flowToken = mode === 'flow' ? Symbol() : undefined;
    this.nextFlowAttempt = 0;
    const shuffle = mode !== 'similar' && mode !== 'flow' && this.snapshot.state.shuffle;
    if (shuffle) {
      next = [selected, ...shuffled(next.filter((_, i) => i !== index))];
      index = 0;
    }
    this.change({ tracks: next, index, positionMs: 0, shuffle, ...(mode === 'flow' ? {repeat: 'off' as const} : {}) });
    this.load(0, true);
  }

  enqueue(track: Track, next = false) {
    track = { ...track, albumGainDb: undefined };
    const { tracks, index } = this.snapshot.state;
    if (tracks.length >= queueLimit) return false;
    if (index === -1) {
      this.change({ tracks: [track], index: 0, positionMs: 0 });
      this.load(0, false);
    } else {
      const result = tracks.slice();
      result.splice(next ? index + 1 : result.length, 0, track);
      this.change({ tracks: result });
    }
    return true;
  }

  playAt(index: number) {
    if (!this.snapshot.state.tracks[index]) return;
    this.rememberListen();
    this.change({ index, positionMs: 0 });
    this.load(0, true);
  }

  remove(index: number) {
    const state = this.snapshot.state;
    if (!state.tracks[index]) return;
    const tracks = state.tracks.filter((_, i) => i !== index);
    if (state.index === index) {
      this.rememberListen();
      const playing = this.snapshot.playing;
      this.change({ tracks, index: Math.min(index, tracks.length - 1), positionMs: 0 });
      this.load(0, playing && tracks.length > 0);
    } else {
      this.change({ tracks, index: state.index - (index < state.index ? 1 : 0) });
    }
  }

  move(from: number, to: number) {
    const { tracks, index } = this.snapshot.state;
    const result = moveInQueue(tracks, index, from, to);
    if (result.tracks !== tracks) this.change(result);
  }

  clearQueue() {
    this.flowToken = undefined;
    this.rememberListen();
    this.change({ tracks: [], index: -1, positionMs: 0 });
    this.load(0, false);
  }

  toggle = () => {
    if (!this.current()) return;
    if (!this.audio.paused) this.audio.pause();
    else this.play();
  };

  private play() {
    if (this.audio.error || this.snapshot.error) this.load(this.snapshot.state.positionMs, true, true);
    else this.startAudio();
  }

  next = () => {
    const state = this.snapshot.state;
    const index = upcoming(state.index, state.tracks.length, state.repeat, false);
    if (index >= 0) this.playAt(index);
  };

  previous = () => {
    const { index, positionMs } = this.snapshot.state;
    if (positionMs > 3000 || index === 0) this.seek(0);
    else if (index > 0) this.playAt(index - 1);
  };

  seek = (ms: number) => {
    this.cancelOverlap();
    if (!this.current() || !Number.isFinite(ms)) return;
    const pos = Math.min(Math.max(0, Math.round(ms)), this.snapshot.durationMs || Number.MAX_SAFE_INTEGER);
    this.lastSample = undefined;
    this.resumeAt = pos;
    if (this.audio.readyState > HTMLMediaElement.HAVE_NOTHING) this.audio.currentTime = pos / 1000;
    this.change({ positionMs: pos });
    this.updateMediaPosition();
  };

  setVolume = (volume: number) => {
    this.publish({ volume: Math.min(1, Math.max(0, volume)) });
    this.audio.volume = this.snapshot.volume;
    this.transitionTick();
    this.persist();
  };

  cycleRepeat = () => {
    const current = repeatModes.indexOf(this.snapshot.state.repeat);
    this.change({ repeat: repeatModes[(current + 1) % repeatModes.length]! });
  };

  toggleShuffle = () => {
    const { shuffle, tracks, index } = this.snapshot.state;
    const queued = !shuffle && index + 2 < tracks.length
      ? [...tracks.slice(0, index + 1), ...shuffled(tracks.slice(index + 1))]
      : tracks;
    this.change({ shuffle: !shuffle, tracks: queued });
  };

  loadRemote = () => {
    if (this.snapshot.conflict) this.apply(this.snapshot.conflict);
  };

  keepLocal = () => {
    const remote = this.snapshot.conflict;
    if (remote) {
      this.queueDirty = true;
      ++this.queueEpoch;
      this.publish({ conflict: null });
      this.change({ revision: remote.revision });
    }
  };

  private apply(state: Playback) {
    this.flowToken = undefined;
    this.rememberListen();
    ++this.epoch;
    this.dirty = false;
    this.queueDirty = false;
    this.publish({ state, conflict: null, syncError: '' });
    this.load(state.positionMs, false);
    this.persist();
  }

  private load(ms: number, play: boolean, keepDraft = false, forceCompatible = false) {
    this.cancelOverlap();
    this.fadeFailed = false;
    const t = this.current();
    this.audio.pause();
    if (!keepDraft) {
      this.draft = undefined;
      this.lastQueuedMs = 0;
    }
    this.resetSample();
    this.resumeAt = ms;
    this.publish({ playing: false, buffering: play, error: '', durationMs: t?.durationMs ?? 0 });
    if (this.audio.hasAttribute('src')) {
      this.audio.removeAttribute('src');
      this.audio.load();
    }
    if (play) this.startAudio(forceCompatible);
    this.updateMediaSession();
  }

  private linearGain(track = this.current()) {
    const db = track?.albumGainDb ?? track?.gainDb ?? 0;
    return Math.pow(10, Math.max(-100, Math.min(60, db)) / 20);
  }

  private startAudio(forceCompatible = false) {
    const track = this.current();
    if (!track) return;
    if (!this.audio.hasAttribute('src')) {
      const quality = this.trackQuality(track, forceCompatible);
      this.compatible = quality !== 'original';
      this.audio.preload = 'metadata';
      this.audio.src = api.media(track.id, quality);
    }
    if (this.crossfade || this.linearGain() !== 1 || this.equalizer.enabled) this.connectSound();
    if (this.gain) this.gain.gain.value = this.linearGain(track);
    if (this.context?.state === 'suspended') void this.context.resume().catch(() => undefined);
    const src = this.audio.src;
    this.publish({ buffering: true, error: '' });
    void this.audio.play().catch((error: unknown) => {
      if (!this.active || this.audio.src !== src || (error instanceof DOMException && error.name === 'AbortError')) return;
      if (error instanceof DOMException && error.name === 'NotSupportedError' && !this.compatible) {
        this.load(this.snapshot.state.positionMs, true, true, true);
        return;
      }
      this.publish({ buffering: false, error: error instanceof DOMException && error.name === 'NotAllowedError'
        ? t('player.pressPlayToStartListening')
        : t('player.thisTrackCouldNotBePlayedCheck') });
    });
  }

  setCrossfade(enabled: boolean) {
    this.crossfade = enabled;
    if (!enabled) this.cancelOverlap();
  }

  private cancelOverlap() {
    const incoming = this.overlap;
    if (incoming) {
      this.overlap = undefined;
      incoming.audio.pause();
      incoming.audio.removeAttribute('src');
      incoming.audio.load();
      incoming.gain?.disconnect();
    }
    this.audio.volume = this.snapshot.volume;
    if (this.gain) this.gain.gain.value = this.linearGain();
  }

  private async extendFlow(token: symbol) {
    this.fetchingFlow = true;
    const queue = this.snapshot.state.tracks;
    try {
      const additions = await api.mix('flow', queue.slice(-100).map((t) => t.id));
      if (!this.active || this.flowToken !== token || !additions.length) return;
      const state = this.snapshot.state;
      const drop = Math.max(0, Math.min(state.index, state.tracks.length + additions.length - queueLimit));
      const ended = this.audio.ended && state.index === state.tracks.length - 1;
      this.change({tracks: [...state.tracks.slice(drop), ...additions], index: state.index - drop});
      if (ended) this.next();
    } catch { this.nextFlowAttempt = Date.now() + 5000; }
    finally { this.fetchingFlow = false; }
  }

  private transitionTick = () => {
    const state = this.snapshot.state;
    if (this.flowToken && !this.fetchingFlow && (this.snapshot.playing || this.audio.ended) &&
        state.index >= state.tracks.length - 3 && Date.now() >= this.nextFlowAttempt) void this.extendFlow(this.flowToken);
    if (!this.crossfade || !this.snapshot.playing || this.audio.paused || this.audio.seeking || this.fadeFailed) return;
    const next = upcoming(state.index, state.tracks.length, state.repeat, true);
    const track = state.tracks[next];
    const left = this.audio.duration - this.audio.currentTime;
    const duration = Math.min(5, this.audio.duration / 2, (track?.durationMs ?? 0) / 2000);
    if (!track || !Number.isFinite(left) || duration <= 0 || left > duration + 3 || left < 0 ||
        this.overlap && (this.overlap.index !== next || this.overlap.id !== track.id)) {
      if (this.overlap) this.cancelOverlap();
      return;
    }
    if (!this.overlap) {
      const audio = new Audio();
      const quality = this.trackQuality(track);
      audio.preload = 'auto';
      audio.volume = 0;
      const gain = this.context?.createGain();
      if (gain && this.context) {
        gain.gain.value = 0;
        this.context.createMediaElementSource(audio).connect(gain).connect(this.audioOutput(this.context));
      }
      audio.src = api.media(track.id, quality);
      this.overlap = {audio, gain, index: next, id: track.id, duration, started:false, compatible: quality !== 'original'};
    }
    const incoming = this.overlap;
    if (incoming.audio.error) { this.fadeFailed = true; this.cancelOverlap(); return; }
    if (left > duration || incoming.audio.readyState < HTMLMediaElement.HAVE_FUTURE_DATA) return;
    if (!incoming.started) {
      incoming.started = true;
      incoming.duration = Math.max(0.1, left);
      void incoming.audio.play().catch(() => { if (this.overlap === incoming) { this.fadeFailed = true; this.cancelOverlap(); } });
    }
    if (!incoming.audio.currentTime || incoming.audio.paused) return;
    const fraction = Math.min(1, incoming.audio.currentTime / incoming.duration);
    const up = Math.sin(fraction * Math.PI / 2), down = Math.cos(fraction * Math.PI / 2);
    if (this.gain) this.gain.gain.value = this.linearGain() * down;
    this.audio.volume = this.snapshot.volume * (this.gain ? 1 : down);
    if (incoming.gain) incoming.gain.gain.value = this.linearGain(track) * up;
    incoming.audio.volume = this.snapshot.volume * (incoming.gain ? 1 : up);
    if (fraction >= 1) this.promoteOverlap();
  };

  private promoteOverlap() {
    const incoming = this.overlap;
    if (!incoming) return;
    this.overlap = undefined;
    this.rememberListen();
    this.bindAudio(this.audio, false);
    this.audio.pause();
    this.audio.removeAttribute('src');
    this.audio.load();
    this.gain?.disconnect();
    this.audio = incoming.audio;
    this.gain = incoming.gain;
    this.compatible = incoming.compatible;
    this.fadeFailed = false;
    this.bindAudio(this.audio, true);
    this.resumeAt = 0;
    const positionMs = Math.round(this.audio.currentTime * 1000);
    this.change({index: incoming.index, positionMs});
    if (this.gain) this.gain.gain.value = this.linearGain();
    this.audio.volume = this.snapshot.volume;
    this.draft = {id:crypto.randomUUID(), trackId: incoming.id, listenedMs:positionMs, playedAt:Date.now()-positionMs};
    this.lastQueuedMs = 0;
    this.resetSample();
    this.onDuration();
    this.updateMediaSession();
    if (this.audio.readyState >= HTMLMediaElement.HAVE_FUTURE_DATA) this.onPlaying();
    else this.onWaiting();
  }

  private onMetadata = () => {
    if (this.resumeAt > 0 && Number.isFinite(this.audio.duration)) {
      this.audio.currentTime = Math.min(this.audio.duration, this.resumeAt / 1000);
    }
    this.resumeAt = 0;
    this.onDuration();
  };

  private onDuration = () => {
    if (Number.isFinite(this.audio.duration)) {
      this.publish({ durationMs: Math.round(this.audio.duration * 1000) });
      this.updateMediaPosition();
    }
  };

  private onPlaying = () => {
    this.publish({ playing: true, buffering: false, error: '' });
    this.updateMediaPosition();
    this.updatePlaybackState();
  };

  private onWaiting = () => {
    if (!this.audio.paused) this.publish({ buffering: true });
  };

  private onPause = () => {
    if (!this.audio.paused || this.audio.ended) return;
    this.cancelOverlap();
    this.resetSample();
    this.publish({ playing: false, buffering: false });
    this.updatePlaybackState();
    this.rememberListen();
    this.persist();
    void this.sync();
    void this.delivery.flush();
  };

  private onEnded = () => {
    if (this.overlap && !this.overlap.audio.paused && !this.overlap.audio.ended) {
      this.promoteOverlap();
      return;
    }
    this.onTime();
    this.rememberListen();
    const { index, tracks, repeat } = this.snapshot.state;
    const next = upcoming(index, tracks.length, repeat, true);
    if (next >= 0) this.playAt(next);
    else { this.cancelOverlap(); this.publish({playing:false,buffering:false}); this.persist(); this.updatePlaybackState(); }
  };

  private onError = () => {
    const error = this.audio.error;
    if (!error || !this.current()) return;
    if (!this.compatible && (error.code === 3 || error.code === 4)) {
      this.load(this.snapshot.state.positionMs, this.snapshot.playing || this.snapshot.buffering, true, true);
      return;
    }
    this.publish({ buffering: false, playing: false, error: navigator.onLine
      ? t('player.audioIsUnavailableForThisTrackTry')
      : t('player.offline') });
    this.updatePlaybackState();
  };

  private onSeeked = () => {
    this.resetSample();
    this.updateMediaPosition();
  };

  private resetSample = () => { this.lastSample = undefined; };

  private onTime = () => {
    const track = this.current();
    if (!track || this.audio.seeking || this.audio.readyState < HTMLMediaElement.HAVE_METADATA) return;
    const position = Math.round(this.audio.currentTime * 1000);
    if ((!this.audio.paused || this.audio.ended) && position !== this.snapshot.state.positionMs) {
      this.change({ positionMs: position }, false);
    }
    if (!this.snapshot.playing) return;
    const now = performance.now();
    const previous = this.lastSample;
    this.lastSample = { at: now, position };
    if (!previous) return;
    const elapsed = Math.min(position - previous.position, (now - previous.at) * 1.5);
    if (elapsed <= 0) return;
    this.draft ??= { id: crypto.randomUUID(), trackId: track.id, listenedMs: 0, playedAt: Date.now() };
    this.draft.listenedMs += Math.round(elapsed);
    this.updateMediaPosition();
  };

  private rememberListen() {
    const draft = this.draft;
    const track = this.current();
    if (!draft || !track || draft.listenedMs <= this.lastQueuedMs || draft.listenedMs < listenThreshold(track.durationMs)) return;
    this.lastQueuedMs = draft.listenedMs;
    const item = { ...draft };
    this.delivery.remember(item);
  }

  private async sync(keepalive = false) {
    if (!this.active || this.isSaving || !this.dirty || this.snapshot.conflict || !navigator.onLine) return;
    if (keepalive && this.queueDirty) return;
    const { state } = this.snapshot;
    const epoch = this.epoch;
    const queueEpoch = this.queueEpoch;
    this.isSaving = true;
    try {
      const saved = await saveQueue(this.username, state, this.queueDirty, keepalive);
      if (!this.active) return;
      this.dirty = epoch !== this.epoch;
      this.queueDirty = queueEpoch !== this.queueEpoch;
      this.publish({ state: { ...this.snapshot.state, revision: saved.revision, device: saved.device, updatedAt: saved.updatedAt }, syncError: '' });
      this.persist();
    } catch (error) {
      if (!this.active) return;
      if (error instanceof ApiError && error.code === 'playback_changed') {
        const detail = error.detail as Schema<'PlaybackConflict'>;
        this.publish({ conflict: detail.playback, syncError: '' });
      } else if (error instanceof ApiError && error.status === 405 && !this.queueDirty) {
        // An older server still accepts full queue saves during a staged update.
        this.queueDirty = true;
      } else {
        this.publish({ syncError: describe(error) });
      }
    } finally {
      this.isSaving = false;
    }
  }

  private async pull() {
    if (!this.active || this.isReading || this.isSaving || !navigator.onLine) return;
    this.isReading = true;
    try {
      const revision = this.snapshot.state.revision;
      const state = await api.playback(revision, this.username);
      if (!this.active) return;
      if (state && revision === this.snapshot.state.revision && state.revision !== revision && !this.isSaving) {
        if (this.dirty || this.snapshot.playing) {
          this.publish({ conflict: state, syncError: '' });
        } else {
          this.apply(state);
        }
      } else if (!this.dirty && this.snapshot.syncError) {
        this.publish({ syncError: '' });
      }
      void this.sync();
    } catch (error) {
      if (this.active) this.publish({ syncError: describe(error) });
    } finally {
      this.isReading = false;
    }
  }

  private onOnline = () => {
    this.rememberListen();
    void this.delivery.flush();
    void this.sync();
  };

  private onPageHide = () => {
    this.rememberListen();
    this.persist();
    void this.delivery.flush(true);
    void this.sync(true);
  };

  private onVisibility = () => {
    if (document.hidden) this.onPageHide();
    else {
      void this.pull();
      void this.delivery.flush();
    }
  };

  private bindMediaSession() {
    if (!('mediaSession' in navigator)) return;
    const actions: [MediaSessionAction, MediaSessionActionHandler][] = [
      ['play', () => this.play()], ['pause', () => this.audio.pause()],
      ['nexttrack', this.next], ['previoustrack', this.previous],
      ['seekto', (event) => { if (event.seekTime !== undefined) this.seek(event.seekTime * 1000); }],
      ['seekforward', (event) => this.seek(this.snapshot.state.positionMs + (event.seekOffset ?? 10) * 1000)],
      ['seekbackward', (event) => this.seek(this.snapshot.state.positionMs - (event.seekOffset ?? 10) * 1000)],
    ];
    for (const [action, handle] of actions) {
      try { navigator.mediaSession.setActionHandler(action, handle); } catch { /* optional platform action */ }
    }
  }

  private clearMediaSession() {
    if (!('mediaSession' in navigator)) return;
    navigator.mediaSession.metadata = null;
    navigator.mediaSession.playbackState = 'none';
    for (const action of ['play', 'pause', 'nexttrack', 'previoustrack', 'seekto', 'seekforward', 'seekbackward'] as const) {
      try { navigator.mediaSession.setActionHandler(action, null); } catch { /* optional platform action */ }
    }
  }

  private updateMediaSession() {
    if (!('mediaSession' in navigator) || !('MediaMetadata' in window)) return;
    const t = this.current();
    navigator.mediaSession.metadata = t ? new MediaMetadata({
      title: t.title, artist: t.artist, album: t.album,
      artwork: t.artworkId ? [{ src: api.artwork(t.artworkId, 640), sizes: '640x640' }] : [],
    }) : null;
    this.updatePlaybackState();
    this.updateMediaPosition();
  }

  private updatePlaybackState() {
    if ('mediaSession' in navigator) {
      navigator.mediaSession.playbackState = this.current() ? (this.audio.paused ? 'paused' : 'playing') : 'none';
    }
  }

  private updateMediaPosition() {
    if (!('mediaSession' in navigator) || !navigator.mediaSession.setPositionState) return;
    const duration = this.snapshot.durationMs / 1000;
    if (duration > 0) {
      navigator.mediaSession.setPositionState({
        duration, position: Math.min(duration, Math.max(0, this.snapshot.state.positionMs / 1000)),
        playbackRate: this.audio.playbackRate,
      });
    } else {
      navigator.mediaSession.setPositionState();
    }
  }
}
