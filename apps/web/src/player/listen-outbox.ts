import type { Schema } from '../api';

export type ListenDraft = Schema<'ListenEvent'> & { id: string };
type Entry = ListenDraft & { username: string };

function openOutbox(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const request = indexedDB.open('roomtone-player', 1);
    request.onupgradeneeded = () => {
      const store = request.result.createObjectStore('listens', { keyPath: ['username', 'id'] });
      store.createIndex('username', 'username');
    };
    request.onerror = () => reject(request.error);
    request.onsuccess = () => {
      const db = request.result;
      db.onversionchange = () => db.close();
      resolve(db);
    };
  });
}

export class ListenOutbox {
  private database?: Promise<IDBDatabase>;

  constructor(private readonly username: string) {}

  private async transaction<T>(
    mode: IDBTransactionMode, work: (store: IDBObjectStore, output: (value: T) => void) => void,
  ): Promise<T> {
    this.database ??= openOutbox().catch((error: unknown) => {
      this.database = undefined;
      throw error;
    });
    const db = await this.database;
    return new Promise((resolve, reject) => {
      const tx = db.transaction('listens', mode);
      let result: T;
      tx.oncomplete = () => resolve(result);
      tx.onabort = () => reject(tx.error);
      work(tx.objectStore('listens'), (value) => { result = value; });
    });
  }

  async put(item: ListenDraft) {
    await this.transaction<void>('readwrite', (store) => {
      const request = store.get([this.username, item.id]);
      request.onsuccess = () => {
        const current = request.result as Entry | undefined;
        if (!current || current.listenedMs < item.listenedMs) store.put({ ...item, username: this.username });
      };
    });
  }

  async all() {
    return this.transaction<ListenDraft[]>('readonly', (store, output) => {
      const request = store.index('username').getAll(this.username);
      request.onsuccess = () => output((request.result as Entry[]).map(({ id, trackId, playedAt, listenedMs }) => ({
        id, trackId, playedAt, listenedMs,
      })).sort((a, b) => a.playedAt - b.playedAt));
    });
  }

  async acknowledge(item: ListenDraft) {
    await this.transaction<void>('readwrite', (store) => {
      const key = [this.username, item.id];
      const request = store.get(key);
      request.onsuccess = () => {
        const current = request.result as Entry | undefined;
        if (current && current.listenedMs <= item.listenedMs) store.delete(key);
      };
    });
  }
}
