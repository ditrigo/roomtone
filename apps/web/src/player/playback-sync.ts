import { ApiError, api } from '../api';
import type { Playback, PlaybackCursor } from '../api';
import { ListenOutbox, type ListenDraft } from './listen-outbox';

export function saveQueue(username: string, state: Playback, full: boolean, keepalive: boolean) {
  const { revision, tracks, index, positionMs, repeat, shuffle } = state;
  const cursor: PlaybackCursor = { revision, index, positionMs, repeat, shuffle };
  return full
    ? api.savePlayback({ ...cursor, tracks }, username)
    : api.savePlaybackProgress(cursor, username, keepalive);
}

// Keep IndexedDB writes ordered. The fallback is included in the persisted player state.
export class ListenDelivery {
  private readonly outbox: ListenOutbox;
  private listenWrite = Promise.resolve();
  private isRecording = false;

  constructor(
    private readonly username: string,
    public fallback: ListenDraft[],
    private readonly active: () => boolean,
    private readonly persist: () => void,
  ) {
    this.outbox = new ListenOutbox(username);
  }

  remember(item: ListenDraft) {
    this.listenWrite = this.listenWrite.then(() => this.outbox.put(item)).catch(() => {
      this.fallback = [...this.fallback.filter((entry) => entry.id !== item.id), item];
      this.persist();
    });
  }

  async flush(keepalive = false) {
    if (this.isRecording || !navigator.onLine) return;
    this.isRecording = true;
    try {
      await this.listenWrite;
      let items: ListenDraft[];
      let durable = true;
      try {
        const migrated = new Map(this.fallback.map((item) => [item.id, item]));
        for (const item of migrated.values()) await this.outbox.put(item);
        items = await this.outbox.all();
        if (migrated.size) {
          this.fallback = this.fallback.filter((queued) => queued.listenedMs > (migrated.get(queued.id)?.listenedMs ?? 0));
          this.persist();
        }
      } catch {
        items = [...this.fallback];
        durable = false;
      }
      for (const item of items) {
        if (!this.active()) break;
        const { id, ...event } = item;
        try {
          await api.record(id, event, this.username, keepalive);
          if (durable) await this.outbox.acknowledge(item);
          else this.fallback = this.fallback.filter((queued) => queued.id !== id || queued.listenedMs > item.listenedMs);
        } catch (error) {
          if (!(error instanceof ApiError) || ![400, 404, 409].includes(error.status) || error.code === 'account_changed') break;
        }
      }
      if (!durable) this.persist();
    } finally {
      this.isRecording = false;
    }
  }
}
