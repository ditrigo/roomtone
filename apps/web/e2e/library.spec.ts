import { expect, test } from '@playwright/test';
import type { Page } from '@playwright/test';

const password = process.env.ROOMTONE_TEST_PASSWORD ?? 'Roomtone-e2e-28!';

const username = 'roomtone-browser';

test.beforeAll(async ({ request }) => {
  const headers = { 'X-Roomtone-Client': 'web' };
  const signedIn = await request.post('/api/v1/session', {headers, data: {username: 'roomtone-admin', password, device: 'Browser fixture setup'}});
  expect(signedIn.status()).toBe(201);
  const added = await request.post('/api/v1/admin/users', {headers, data: {name: username, password, role: 'listener', createAccount: true}});
  if (added.status() === 409) expect((await added.json()).code).toBe('duplicate_user');
  else expect(added.status()).toBe(201);
  await request.delete('/api/v1/session', {headers});
});

async function signIn(page: Page, start = '/') {
  await page.goto(start);
  await page.getByLabel('Username', { exact: true }).fill(username);
  await page.getByLabel('Password', { exact: true }).fill(password);
  await page.getByRole('button', { name: 'Sign in', exact: true }).click();
  await expect(page.getByRole('region', { name: 'Music player' })).toBeVisible();
}

async function search(page: Page, term: string) {
  await page.getByLabel('Search your library').fill(term);
  await expect(page.getByRole('heading', { name: 'Search', exact: true })).toBeVisible();
}

test('sign-in, library, favorites and playlist editing', async ({ page }) => {
  await signIn(page);
  await expect(page.getByRole('heading', { name: 'Listen now' })).toBeVisible();
  await expect(page.getByRole('region', { name: 'Latest addition' })).toBeVisible();
  await search(page, 'Glass Transit');
  await page.getByRole('link', { name: 'Open Glass Transit' }).click();
  await expect(page.getByRole('heading', { name: 'Glass Transit' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Night Platform', exact: true })).toBeVisible();

  const like = page.getByRole('button', { name: 'Add Night Platform to favorites' });
  if (await page.getByRole('button', { name: 'Remove Night Platform from favorites' }).count()) {
    await page.getByRole('button', { name: 'Remove Night Platform from favorites' }).first().click();
  }
  await like.first().click();
  await expect(page.getByRole('button', { name: 'Remove Night Platform from favorites' }).first()).toHaveAttribute('aria-pressed', 'true');
  await page.getByRole('navigation', { name: 'Main navigation' }).getByRole('link', { name: 'Favorites' }).click();
  await expect(page.getByRole('button', { name: 'Night Platform', exact: true })).toBeVisible();

  const name = `Playback sequence ${Date.now()}`;
  await page.getByRole('navigation', { name: 'Main navigation' }).getByRole('button', { name: 'New playlist' }).click();
  await page.getByLabel('Playlist name').fill(name);
  await page.getByRole('button', { name: 'Create playlist', exact: true }).click();
  await expect(page.getByRole('heading', { name, exact: true })).toBeVisible();
  for (const song of ['Night Platform', 'Red Signal']) {
    await search(page, song);
    await page.getByRole('button', { name: `More actions for ${song}` }).click();
    await page.getByRole('button', { name: 'Add to playlist', exact: true }).click();
    await page.getByRole('dialog').getByRole('button', { name, exact: true }).click();
    await expect(page.getByRole('dialog')).toHaveCount(0);
  }
  await page.getByRole('navigation', { name: 'Main navigation' }).getByRole('link', { name, exact: true }).click();
  await expect(page.getByRole('button', { name: 'Red Signal', exact: true })).toBeVisible();
  await page.getByRole('button', { name: 'More actions for Red Signal' }).click();
  await page.getByRole('button', { name: 'Move up in playlist' }).click();
  await expect(page.locator('.track-list li').first()).toContainText('Red Signal');
  await page.getByRole('button', { name: 'Rename playlist' }).click();
  await page.getByLabel('Playlist name').fill(name + ' edited');
  await page.getByRole('button', { name: 'Save name', exact: true }).click();
  await expect(page.getByRole('heading', { name: name + ' edited', exact: true })).toBeVisible();
  await page.getByRole('button', { name: 'Delete playlist' }).click();
  await page.getByRole('dialog').getByRole('button', { name: 'Delete playlist', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Playlists', exact: true })).toBeVisible();
});

test('real audio, seek, queue restore and session management', async ({ page, browser, baseURL }) => {
  await signIn(page);
  const acknowledged = page.waitForResponse((response) =>
    response.request().method() === 'PUT' && response.status() === 204 && response.url().includes('/api/v1/history/'));
  await search(page, 'Night Platform');
  await page.getByRole('button', { name: 'Play Night Platform', exact: true }).click();
  const transport = page.getByRole('region', { name: 'Music player' });
  await expect(transport.getByRole('button', { name: 'Pause', exact: true })).toBeVisible();
  await expect.poll(() => page.evaluate(() => navigator.mediaSession.metadata?.title)).toBe('Night Platform');
  await expect.poll(async () => Number(await transport.getByLabel('Playback position').inputValue())).toBeGreaterThan(700);
  await transport.getByLabel('Playback position').press('End');
  await transport.getByLabel('Playback position').press('Home');
  if (await transport.getByRole('button', { name: 'Play', exact: true }).isVisible()) {
    await transport.getByRole('button', { name: 'Play', exact: true }).click();
  }
  await expect.poll(async () => Number(await transport.getByLabel('Playback position').inputValue()), { timeout: 20_000 }).toBeGreaterThan(13_250);
  await transport.getByRole('button', { name: 'Pause', exact: true }).click();
  await expect.poll(async () => {
    const response = await page.request.get('/api/v1/playback');
    const state: { positionMs: number } = await response.json();
    return state.positionMs;
  }, { timeout: 9000 }).toBeGreaterThan(13_000);

  await page.getByRole('navigation', { name: 'Main navigation' }).getByRole('link', { name: 'History', exact: true }).click();
  const eventId = (await acknowledged).url().split('/').at(-1);
  const history = await (await page.request.get('/api/v1/history?limit=20')).json() as {
    items: { playId: string; playedAt: number; track: {title: string} }[];
  };
  const event = history.items.find((item) => item.playId === eventId);
  expect(event?.track.title).toBe('Night Platform');
  const playedRow = page.locator('.track-list li').filter({has: page.locator(`time[datetime="${new Date(event!.playedAt).toISOString()}"]`)});
  await expect(playedRow.getByRole('button', {name: 'Night Platform', exact: true})).toBeVisible();
  await page.getByRole('link', { name: 'Listening stats' }).last().click();
  await expect(page.getByRole('heading', { name: 'Listening stats', exact: true })).toBeVisible();
  await expect(page.getByRole('heading', { name: 'Top tracks' })).toBeVisible();

  const second = await browser.newContext({ baseURL, ignoreHTTPSErrors: true });
  try {
    const device = await second.newPage();
    const mediaRequests: string[] = [];
    device.on('request', (request) => {
      if (new URL(request.url()).pathname.startsWith('/api/v1/media/')) mediaRequests.push(request.url());
    });
    await signIn(device);
    const mini = device.getByRole('region', { name: 'Music player' });
    const position = mini.getByLabel('Playback position');
    await expect(mini.getByText('Night Platform')).toBeVisible();
    await expect(mini.getByRole('button', { name: 'Play', exact: true })).toBeVisible();
    await expect.poll(async () => Number(await position.inputValue())).toBeGreaterThan(13_000);
    expect(mediaRequests).toEqual([]);
    await mini.getByRole('button', { name: 'Open queue' }).click();
    await expect(device.getByRole('dialog', { name: 'Play queue' })).toContainText('Night Platform');
    await device.getByRole('button', { name: 'Close', exact: true }).click();
    await device.reload();
    await expect(mini.getByText('Night Platform')).toBeVisible();
    await position.fill('5000');
    await expect(position).toHaveValue('5000');
    expect(mediaRequests).toEqual([]);
    await mini.getByRole('button', { name: 'Play', exact: true }).click();
    await expect(mini.getByRole('button', { name: 'Pause', exact: true })).toBeVisible();
    await expect.poll(async () => Number(await position.inputValue())).toBeGreaterThan(5200);
    expect(mediaRequests.length).toBeGreaterThan(0);
  } finally {
    await second.close();
  }
  await page.getByRole('link', { name: `Settings for ${username}` }).click();
  await expect(page.getByRole('heading', { name: 'Signed-in devices' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Revoke access', exact: true }).first()).toBeVisible();
});

test('browser data saver persists and works with an unknown network type', async ({ page }) => {
  await page.addInitScript(() => {
    Object.defineProperty(navigator, 'connection', { configurable: true, value: { saveData: false } });
  });
  await signIn(page, '/settings');
  const dataSaver = page.getByRole('switch', { name: /Data saver in this browser/ });
  const wifi = page.getByRole('combobox', { name: 'Wi-Fi and wired audio' });
  await expect(wifi).toHaveValue('original');
  await dataSaver.check();
  await page.reload();
  await expect(dataSaver).toBeChecked();

  await search(page, 'Night Platform');
  const media = () => page.waitForRequest((request) => new URL(request.url()).pathname.startsWith('/api/v1/media/'));
  const play = page.getByRole('button', { name: 'Play Night Platform', exact: true });
  const first = media();
  await play.click();
  expect(new URL((await first).url()).searchParams.get('bitrate')).toBe('96');

  await page.getByRole('link', { name: `Settings for ${username}` }).click();
  await dataSaver.uncheck();
  await search(page, 'Night Platform');
  const original = media();
  await play.click();
  expect(new URL((await original).url()).search).toBe('');

  await page.evaluate(() => {
    (navigator as Navigator & { connection: { saveData: boolean } }).connection.saveData = true;
  });
  const browserPreference = media();
  await play.click();
  expect(new URL((await browserPreference).url()).searchParams.get('bitrate')).toBe('96');
});

test('mobile layout and reachable playback controls', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await signIn(page);
  const navigation = page.getByRole('navigation', { name: 'Mobile navigation' });
  await expect(navigation).toBeVisible();
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth)).toBe(390);
  await navigation.getByRole('link', { name: 'Search' }).click();
  await search(page, 'Open Water');
  await page.getByRole('button', { name: 'Play Open Water', exact: true }).click();
  const transport = page.getByRole('region', { name: 'Music player' });
  await transport.getByRole('button', { name: 'Open now playing' }).click();
  await expect(page.getByRole('dialog', { name: 'Now playing' })).toBeVisible();
  await expect(page.getByRole('dialog').getByText('Open Water')).toBeVisible();
  await page.getByRole('dialog').getByRole('button', { name: 'Open queue', exact: true }).click();
  await expect(page.getByRole('dialog', { name: 'Play queue' })).toBeVisible();
});

test('saves three quality profiles and uses the mobile profile on the next track', async ({ page }) => {
  await page.addInitScript(() => {
    Object.defineProperty(navigator, 'connection', { configurable: true, value: { type: 'wifi' } });
  });
  await signIn(page, '/settings');
  const wifi = page.getByRole('combobox', { name: 'Wi-Fi and wired audio' });
  const mobile = page.getByRole('combobox', { name: /Mobile data audio/ });
  const download = page.getByRole('combobox', { name: /Android downloads/ });
  const before = await (await page.request.get('/api/v1/settings')).json();
  try {
    await wifi.selectOption('compatible');
    await expect(wifi).toHaveValue('compatible');
    await mobile.selectOption('economy');
    await expect(mobile).toHaveValue('economy');
    await download.selectOption('economy');
    await expect(download).toHaveValue('economy');
    await page.reload();
    await expect(download).toHaveValue('economy');
    await expect(wifi).toHaveValue('compatible');
    await expect(mobile).toHaveValue('economy');
    await search(page, 'Glass Transit');
    await page.getByRole('link', { name: 'Open Glass Transit' }).click();
    const wifiSource = page.waitForRequest(request => {
      const url = new URL(request.url());
      return url.pathname.includes('/media/') && url.search === '?format=mp3';
    });
    await page.getByRole('button', { name: 'Play album', exact: true }).click();
    await wifiSource;
    await page.evaluate(() => {
      (navigator as Navigator & { connection: { type: string } }).connection.type = 'cellular';
    });
    const mobileSource = page.waitForRequest(request => {
      const url = new URL(request.url());
      return url.pathname.includes('/media/') && url.searchParams.get('bitrate') === '96';
    });
    await page.getByRole('region', { name: 'Music player' }).getByRole('button', { name: 'Next track', exact: true }).click();
    await mobileSource;
  } finally {
    const { wifiQuality, mobileQuality, downloadQuality } = before;
    await page.request.patch('/api/v1/settings', { headers: { 'X-Roomtone-Client': 'web' }, data: { wifiQuality, mobileQuality, downloadQuality } });
  }
});

test('search preserves rapid typing, edits and browser history', async ({page}) => {
  await signIn(page);
  await page.keyboard.press('Control+k');
  const field = page.getByLabel('Search your library');
  await expect(field).toBeFocused();
  await field.pressSequentially('Glass Transit');
  await expect(field).toHaveValue('Glass Transit');
  await expect(page).toHaveURL(/search\?q=Glass%20Transit$/);
  await page.getByRole('link', {name:'Open Glass Transit'}).click();
  await expect(field).toHaveValue('');
  await page.goBack();
  await expect(field).toHaveValue('Glass Transit');
  await field.press('End');
  await field.press('ArrowLeft');
  await field.press('Backspace');
  await field.press('i');
  await expect(field).toHaveValue('Glass Transit');
  await page.getByRole('button', {name:'Clear search'}).click();
  await expect(field).toHaveValue('');
  await field.pressSequentially('ТРАВМА');
  await expect(field).toHaveValue('ТРАВМА');
  await expect(page.getByText('Shared Frequency', {exact:true}).first()).toBeVisible();
  await field.fill('Open Water');
  await expect(page.getByRole('button', {name:'Play Open Water', exact:true})).toBeVisible();
  await expect(page.getByText('Shared Frequency', {exact:true})).toHaveCount(0);
});

test('a listener cannot export server diagnostics', async ({page}) => {
  await signIn(page, '/settings');
  await expect(page.getByRole('button', {name:'Export report'})).toHaveCount(0);
  expect((await page.request.get('/api/v1/admin/status')).status()).toBe(403);
});

test('mobile playback resumes in one action and preserves focus on closing the queue', async ({page}) => {
  await page.setViewportSize({width:360,height:740});
  await signIn(page);
  await search(page, 'Night Platform');
  await page.getByRole('button', {name:'Play Night Platform', exact:true}).click();
  const bar = page.getByRole('region', {name:'Music player'});
  const position = bar.getByLabel('Playback position');
  await expect.poll(async () => Number(await position.inputValue())).toBeGreaterThan(500);
  await bar.getByRole('button', {name:'Pause', exact:true}).click();
  await page.getByRole('navigation', {name:'Mobile navigation'}).getByRole('link', {name:'Home'}).click();
  const resume = page.getByRole('button', {name:/Continue listening/});
  await expect(resume).toBeInViewport();
  await resume.click();
  await expect(bar.getByRole('button', {name:'Pause', exact:true})).toBeVisible();
  await expect(resume).toHaveCount(0);
  const queue = bar.getByRole('button', {name:'Open queue', exact:true});
  await queue.click();
  await expect(page.getByRole('dialog')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(queue).toBeFocused();
});

test('pasting a new query supersedes an unfinished search', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-write', 'clipboard-read']);
  await signIn(page);
  const field = page.getByLabel('Search your library');
  let release!: () => void;
  const gate = new Promise<void>(resolve => { release = resolve; });
  let finish!: () => void;
  const delivered = new Promise<void>(resolve => { finish = resolve; });
  await page.route('**/api/v1/search?q=Glass**', async route => {
    try {
      const response = await route.fetch();
      await gate;
      await route.fulfill({ response });
    } finally {
      finish();
    }
  });
  const first = page.waitForRequest('**/api/v1/search?q=Glass**');
  await field.fill('Glass');
  await first;
  const result = page.getByRole('button', { name: 'Play Open Water', exact: true });
  try {
    await page.evaluate(() => navigator.clipboard.writeText('Open Water'));
    await field.selectText();
    await field.press('Control+v');
    await expect(result).toBeVisible();
  } finally {
    release();
  }
  await delivered;
  await expect(field).toHaveValue('Open Water');
  await expect(result).toBeVisible();
  await expect(page.getByRole('link', { name: 'Open Glass Transit' })).toHaveCount(0);
});
