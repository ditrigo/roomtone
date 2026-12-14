import { expect, test } from '@playwright/test';
import type { APIRequestContext, Page } from '@playwright/test';
import type { Playback, PlaylistDetail, Schema, Track } from '../src/api';

const username = 'roomtone-longlists';
const password = process.env.ROOMTONE_TEST_PASSWORD ?? 'Roomtone-e2e-28!';
const webHeaders = { 'X-Roomtone-Client': 'web' };
const nativeHeaders = { 'X-Roomtone-Client': 'android' };

async function provision(request: APIRequestContext) {
  const login = await request.post('/api/v1/session/native', { headers: nativeHeaders, data: {
    username: 'roomtone-admin', password, device: 'Playback regression provisioning',
  } });
  expect(login.status()).toBe(201);
  const { token } = await login.json() as { token: string };
  const headers = { ...nativeHeaders, Authorization: `Bearer ${token}` };
  try {
    const response = await request.post('/api/v1/admin/users', { headers, data: {
      name: username, password, role: 'listener', createAccount: true,
    } });
    expect([201, 409]).toContain(response.status());
  } finally {
    await request.delete('/api/v1/session', { headers });
  }
}

async function signIn(page: Page) {
  await page.goto('/');
  await page.getByLabel('Username', { exact: true }).fill(username);
  await page.getByLabel('Password', { exact: true }).fill(password);
  await page.getByRole('button', { name: 'Sign in', exact: true }).click();
  await expect(page.getByRole('region', { name: 'Music player' })).toBeVisible();
}

async function tracks(page: Page) {
  const response = await page.request.get('/api/v1/search?q=Glass%20Transit');
  const data = await response.json() as Schema<'Search'>;
  const id = data.albums[0]?.id;
  expect(id).toBeTruthy();
  const album = await page.request.get(`/api/v1/albums/${id}`);
  const detail = await album.json() as Schema<'AlbumDetail'>;
  return detail.tracks as [Track, Track];
}

async function playlist(page: Page, ids: string[]) {
  const response = await page.request.post('/api/v1/playlists', {
    headers: webHeaders, data: { name: `Playback regression ${crypto.randomUUID().slice(0, 8)}`, ids },
  });
  expect(response.status()).toBe(201);
  return await response.json() as PlaylistDetail;
}

test.beforeEach(async ({ request }) => { await provision(request); });

test('removing the last track clears the playlist on the server', async ({ page }) => {
  await signIn(page);
  const [first] = await tracks(page);
  const list = await playlist(page, [first.id]);
  const apiPath = `/api/v1/playlists/${list.id}`;
  try {
    await page.route(apiPath, (route) => route.abort('internetdisconnected'), { times: 1 });
    await page.goto(`/playlists/${list.id}`);
    await page.getByRole('button', { name: `More actions for ${first.title}` }).click();
    await page.getByRole('button', { name: 'Remove from playlist' }).click();
    await expect(page.getByText('This playlist is empty', { exact: true })).toBeVisible();
    await page.reload();
    await expect(page.getByText('This playlist is empty', { exact: true })).toBeVisible();
    const stale = await page.request.put(apiPath + '/tracks', {
      headers: webHeaders, data: { ids: [first.id], revision: list.revision },
    });
    expect(stale.status()).toBe(409);
  } finally {
    await page.request.delete(apiPath, { headers: webHeaders });
  }
});

test('selected-track playback crosses index 1200 and resumes on another device', async ({ page, browser, baseURL }) => {
  const account = await browser.newContext({ baseURL, ignoreHTTPSErrors: true });
  await signIn(page);
  const player = page.getByRole('region', { name: 'Music player' });
  const [first, second] = await tracks(page);
  const ids = Array.from({ length: 10_000 }, (_, index) => index === 1199 || index === 1201 ? second.id : first.id);
  const list = await playlist(page, ids);
  try {
    if (await player.getByRole('button', { name: 'Shuffle', exact: true }).getAttribute('aria-pressed') === 'true') {
      await player.getByRole('button', { name: 'Shuffle', exact: true }).click();
    }
    await page.goto(`/playlists/${list.id}`);
    await page.getByLabel('Track range').selectOption('1080');
    await page.getByRole('button', { name: `Play ${second.title}`, exact: true }).click();
    const seek = player.getByLabel('Playback position');
    await expect.poll(async () => Number(await seek.inputValue())).toBeGreaterThan(300);
    await expect.poll(async () => {
      const state = await (await page.request.get('/api/v1/playback')).json() as Playback;
      return { index: state.index, count: state.tracks.length };
    }).toEqual({ index: 1199, count: ids.length });
    const progress = page.waitForRequest((request) =>
      request.method() === 'PATCH' && new URL(request.url()).pathname === '/api/v1/playback');
    await seek.press('End');
    const progressRequest = await progress;
    expect(progressRequest.postData()?.length).toBeLessThan(160);
    expect(progressRequest.postDataJSON()).not.toHaveProperty('tracks');
    await expect.poll(() => page.evaluate(() => navigator.mediaSession.metadata?.title)).toBe(first.title);
    await expect.poll(async () => Number(await seek.inputValue())).toBeGreaterThan(500);
    await player.getByRole('button', { name: 'Pause', exact: true }).click();
    await expect.poll(async () => {
      const state = await (await page.request.get('/api/v1/playback')).json() as Playback;
      return state.index === 1200 && state.positionMs > 500 && state.tracks.length === ids.length;
    }).toBe(true);

    const resumed = await account.newPage();
    await signIn(resumed);
    const remotePlayer = resumed.getByRole('region', { name: 'Music player' });
    await expect(remotePlayer.getByRole('button', { name: 'Play', exact: true })).toBeEnabled();
    await expect.poll(async () => Number(await remotePlayer.getByLabel('Playback position').inputValue())).toBeGreaterThan(500);
    await expect(remotePlayer.getByText(first.title, { exact: true })).toBeVisible();
    await remotePlayer.getByRole('button', { name: 'Open queue' }).click();
    await expect(resumed.getByRole('dialog').getByLabel('Track range')).toHaveValue('1200');

    await player.getByRole('button', { name: 'Shuffle', exact: true }).click();
    await page.getByRole('button', { name: 'Play playlist', exact: true }).click();
    await expect.poll(async () => {
      const state = await (await page.request.get('/api/v1/playback')).json() as Playback;
      return {
        first: state.tracks[0]?.id, index: state.index, shuffle: state.shuffle, count: state.tracks.length,
        occurrences: state.tracks.filter((track) => track.id === second.id).length,
      };
    }).toEqual({ first: first.id, index: 0, shuffle: true, count: ids.length, occurrences: 2 });
  } finally {
    await account.close();
    await page.request.delete(`/api/v1/playlists/${list.id}`, { headers: webHeaders });
  }
});

test('more than 100 pending listens survive reload and an acknowledgement lost in transit', async ({ page }) => {
  test.setTimeout(75_000);
  await signIn(page);
  await page.request.patch('/api/v1/settings', { headers: webHeaders, data: { scrobble: false } });
  const [track] = await tracks(page);
  const now = Date.now();
  const events = Array.from({ length: 105 }, (_, index) => ({
    id: crypto.randomUUID(), trackId: track.id, listenedMs: track.durationMs, playedAt: now - index,
  }));
  const { id, ...listen } = events[0]!;
  const changedAccount = await page.request.put(`/api/v1/history/${id}`, {
    headers: { ...webHeaders, 'X-Roomtone-Account': 'roomtone-admin' }, data: listen,
  });
  expect(changedAccount.status()).toBe(409);
  await page.addInitScript(({ username, events }) => {
    if (sessionStorage.getItem('test-listen-outbox')) return;
    sessionStorage.setItem('test-listen-outbox', 'seeded');
    localStorage.setItem(`roomtone:player:v1:${username}`, JSON.stringify({
      state: { revision: 0, tracks: [], index: -1, positionMs: 0, repeat: 'off', shuffle: false },
      listens: events,
    }));
  }, { username, events });
  const pattern = '**/api/v1/history/*';
  let lostAcknowledgement = false;
  await page.route(pattern, async (route) => {
    if (!lostAcknowledgement) {
      const response = await route.fetch();
      expect(response.status()).toBe(204);
      lostAcknowledgement = true;
    }
    await route.abort();
  });
  await page.reload();
  await expect.poll(() => lostAcknowledgement, { timeout: 15_000 }).toBe(true);
  await expect.poll(() => page.evaluate(async (name) => {
    return new Promise<number>((resolve, reject) => {
      const open = indexedDB.open('roomtone-player');
      open.onsuccess = () => {
        const db = open.result;
        const tx = db.transaction('listens');
        const count = tx.objectStore('listens').index('username').count(name);
        count.onsuccess = () => resolve(count.result);
        tx.oncomplete = () => db.close();
        tx.onabort = () => reject(tx.error);
      };
      open.onerror = () => reject(open.error);
    });
  }, username)).toBe(105);
  await page.unroute(pattern);
  await page.reload();
  const expected = new Set<string>(events.map((event) => event.id));
  await expect.poll(async () => {
    const history = [];
    for (const offset of [0, 100]) {
      const response = await page.request.get(`/api/v1/history?limit=100&offset=${offset}`);
      history.push(...(await response.json() as Schema<'HistoryPage'>).items);
    }
    return history.filter((item) => expected.has(item.playId)).map((item) => item.playId).sort();
  }, { timeout: 45_000 }).toEqual([...expected].sort());
});
