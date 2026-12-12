import { expect, test } from '@playwright/test';
import type { Page } from '@playwright/test';

const password = process.env.ROOMTONE_TEST_PASSWORD ?? 'Roomtone-e2e-28!';
const headers = { 'X-Roomtone-Client': 'web' };
const image = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR4nGPQqUwGAAHdAQko+sSIAAAAAElFTkSuQmCC', 'base64');

async function signIn(page: Page, start: string, username = 'roomtone-admin') {
  await page.goto(start);
  await page.getByLabel('Username', { exact: true }).fill(username);
  await page.getByLabel('Password', { exact: true }).fill(password);
  await page.getByRole('button', { name: 'Sign in', exact: true }).click();
}

test('music service status, verified provisioning and actual sign-in', async ({ page, browser, baseURL }) => {
  await signIn(page, '/settings');
  const service = page.getByRole('region', { name: 'Music service' });
  await expect(service).toContainText('The music service is available.');
  await expect(service).toContainText(/Tracks found [1-9]/);
  await expect(service).toContainText('Last scan');
  await page.getByRole('link', { name: 'Manage users' }).click();
  await page.getByRole('button', { name: 'Add user' }).click();
  const dialog = page.getByRole('dialog', { name: 'Add user' });
  const username = `catalog-e2e-${Date.now()}`;
  await dialog.getByLabel('Username').fill(username);
  await dialog.getByLabel('Account password').fill(password);
  await dialog.getByRole('button', { name: 'Grant access' }).click();
  await expect(dialog.getByRole('alert')).toContainText('Access was not granted');
  await dialog.getByLabel('Music account').selectOption('create');
  await dialog.getByLabel('New password').fill(password);
  await dialog.getByRole('button', { name: 'Create account' }).click();
  await expect(page.getByRole('dialog')).toHaveCount(0);
  const added = page.locator('.user-row').filter({ hasText: username });
  await expect(added).toContainText('Active');
  const device = await browser.newContext({ baseURL, ignoreHTTPSErrors: true });
  try {
    const listener = await device.newPage();
    await signIn(listener, '/tracks', username);
    await expect(listener.getByRole('heading', { name: 'All tracks' })).toBeVisible();
    await expect(listener.getByRole('button', { name: 'Night Platform', exact: true })).toBeVisible();
  } finally {
    await device.close();
    await added.getByRole('button', { name: 'Disable', exact: true }).click();
    await expect(added).toContainText('Disabled');
  }
});

test('external track can be filtered, corrected, searched and reset', async ({ page }) => {
  await signIn(page, '/tracks');
  const original = 'Morning Wire';
  await expect(page.getByRole('heading', { name: 'All tracks' })).toBeVisible();
  await page.getByRole('combobox', { name: 'Genre', exact: true }).selectOption('Ambient');
  await page.getByRole('combobox', { name: 'Year', exact: true }).selectOption('2025');
  const results = await page.request.get('/api/v1/tracks?genre=Ambient&year=2025');
  const items = (await results.json()).items as { id: string; title: string; artworkId: string }[];
  const item = items.find((track) => track.title === original);
  expect(item).toBeDefined();
  const id = item!.id;
  const endpoint = `/api/v1/tracks/${id}`;
  const replacement = `Corrected Catalog ${Date.now()}`;
  const audio = async () => (await page.request.get(`/api/v1/media/${id}`, { headers: { Range: 'bytes=0-63' } })).body();
  const before = await audio();
  try {
    await page.goto(`/tracks/${id}`);
    await expect(page.getByRole('heading', { name: original })).toBeVisible();
    await page.getByRole('button', { name: 'Edit metadata and cover' }).click();
    const dialog = page.getByRole('dialog');
    await dialog.getByLabel('Title', { exact: true }).fill(replacement);
    await dialog.getByLabel('Genre', { exact: true }).fill('Test ambient');
    await dialog.getByRole('button', { name: 'Save tags', exact: true }).click();
    await expect(page.getByRole('heading', { name: replacement })).toBeVisible();
    await page.getByRole('button', { name: 'Edit metadata and cover' }).click();
    const upload = dialog.getByLabel('Replace cover (PNG or JPEG)', { exact: true });
    await upload.setInputFiles({ name: 'broken.png', mimeType: 'image/png', buffer: Buffer.from('broken image') });
    await expect(dialog.getByRole('alert')).toContainText('Select a PNG or JPEG');
    await upload.setInputFiles({ name: 'test-cover.png', mimeType: 'image/png', buffer: image });
    await expect(dialog).toHaveCount(0);
    const after = await (await page.request.get(endpoint)).json() as { artworkId: string; title: string; genre: string };
    expect(after).toMatchObject({ artworkId: expect.stringMatching(/^rtcover-/), title: replacement, genre: 'Test ambient' });
    expect(await (await page.request.get(`/api/v1/artwork/${after.artworkId}`)).body()).toEqual(image);
    expect(await audio()).toEqual(before);
    await page.getByLabel('Search your library').fill(replacement);
    await expect(page.getByRole('button', { name: replacement, exact: true })).toBeVisible();
    const originalSearch = await page.request.get(`/api/v1/search?q=${encodeURIComponent(original)}`);
    const correctedSearch = await page.request.get(`/api/v1/search?q=${encodeURIComponent('test-ambient 2025 Fallow')}`);
    for (const response of [originalSearch, correctedSearch]) {
      expect((await response.json()).tracks.filter((track: {id: string}) => track.id === id))
        .toEqual([expect.objectContaining({ title: replacement })]);
    }
    await page.goto(`/tracks/${id}`);
    await expect(page.getByRole('heading', { name: replacement })).toBeVisible();
    await page.getByRole('button', { name: 'Edit metadata and cover' }).click();
    await dialog.getByRole('button', { name: 'Restore original cover' }).click();
    await expect(dialog).toHaveCount(0);
    await page.getByRole('button', { name: 'Edit metadata and cover' }).click();
    await dialog.getByRole('button', { name: 'Restore original tags' }).click();
    await expect(page.getByRole('heading', { name: original })).toBeVisible();
  } finally {
    await page.request.delete(`${endpoint}/metadata`, { headers });
    await page.request.delete(`${endpoint}/artwork`, { headers });
  }
});

test('custom artwork fits each requested size and revalidates privately', async ({ page, request }) => {
  await signIn(page, '/');
  await expect(page.getByRole('region', { name: 'Music player' })).toBeVisible();
  const search = await page.request.get('/api/v1/search?q=Morning%20Wire');
  const { tracks } = await search.json() as { tracks: { id: string }[] };
  const track = `/api/v1/tracks/${tracks[0]!.id}`;
  const original = Buffer.from(await page.evaluate(() => {
    const canvas = document.createElement('canvas');
    canvas.width = 1440;
    canvas.height = 720;
    const context = canvas.getContext('2d')!;
    const gradient = context.createLinearGradient(0, 0, canvas.width, canvas.height);
    gradient.addColorStop(0, 'transparent');
    gradient.addColorStop(1, 'navy');
    context.fillStyle = gradient;
    context.fillRect(0, 0, canvas.width, canvas.height);
    return canvas.toDataURL('image/png').split(',')[1]!;
  }), 'base64');
  const upload = await page.request.put(`${track}/artwork`, { headers: {...headers, 'Content-Type': 'image/png'}, data: original });
  expect(upload.status()).toBe(204);
  try {
    const { artworkId } = await (await page.request.get(track)).json() as { artworkId: string };
    const artwork = `/api/v1/artwork/${artworkId}`;
    const tags = new Set<string>();
    for (const size of [96, 320, 640, 960]) {
      const path = size === 320 ? artwork : `${artwork}?size=${size}`;
      const response = await page.request.get(path);
      expect(response.status()).toBe(200);
      const data = await response.body();
      expect([data.readUInt32BE(16), data.readUInt32BE(20)]).toEqual([size, size / 2]);
      expect(response.headers()['content-type']).toBe('image/png');
      const tag = response.headers().etag!;
      expect(tag).toBeTruthy();
      tags.add(tag);
      if (size === 96) {
        expect(data.length).toBeLessThan(original.length);
        const head = await page.request.head(path);
        expect(head.headers()['content-length']).toBe(String(data.length));
        expect((await head.body()).length).toBe(0);
        const conditional = { headers: { 'If-None-Match': tag } };
        const cached = await page.request.get(path, conditional);
        expect(cached.status()).toBe(304);
        expect(cached.headers()['cache-control']).toContain('private');
        expect((await cached.body()).length).toBe(0);
        expect((await page.request.get(artwork, conditional)).status()).toBe(200);
        expect((await request.get(path, conditional)).status()).toBe(401);
      }
    }
    expect(tags.size).toBe(4);
  } finally {
    await page.request.delete(`${track}/artwork`, { headers });
  }
});

test('collaborators have their own artist pages and comma names can stay intact', async ({ page }) => {
  await signIn(page, '/');
  const search = page.getByLabel('Search your library');
  await search.fill('shared frequency');
  const row = page.locator('.track-row').filter({ hasText: 'Shared Frequency' });
  const trauma = row.getByRole('link', { name: 'ТРАВМА', exact: true });
  const soda = row.getByRole('link', { name: 'SODA LUV', exact: true });
  await expect(trauma).toBeVisible();
  await expect(soda).toBeVisible();
  const artistPaths = [await trauma.getAttribute('href'), await soda.getAttribute('href')];
  for (const [index, artist] of ['ТРАВМА', 'SODA LUV'].entries()) {
    await page.goto(artistPaths[index]!);
    await expect(page.getByRole('heading', { name: artist, exact: true })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Shared Frequency', exact: true })).toBeVisible();
  }
  await search.fill('Single Credit');
  const single = page.locator('.track-row').filter({ hasText: 'Single Credit' });
  await expect(single.getByRole('link', { name: 'Tyler, The Creator', exact: true })).toBeVisible();
  await expect(single.locator('.track-artist a')).toHaveCount(1);
});

test.describe('Russian on a narrow screen', () => {
  test.use({ locale: 'ru-RU', viewport: { width: 390, height: 844 } });
  test('uses English if the optional catalog is unavailable', async ({ page }) => {
    let blocked = false;
    await page.route((url) => /\/assets\/ru-[\w-]+\.js$|\/src\/locales\/ru\.ts$/.test(url.pathname), async (route) => {
      blocked = true;
      await route.abort();
    });
    await page.goto('/tracks');
    await expect(page.getByRole('button', { name: 'Sign in', exact: true })).toBeVisible();
    await expect(page.locator('html')).toHaveAttribute('lang', 'en');
    expect(blocked).toBe(true);
  });

  test('catalog and admin screens follow the browser language', async ({ page }) => {
    await page.goto('/tracks');
    await page.getByLabel('Имя пользователя', { exact: true }).fill('roomtone-admin');
    await page.getByLabel('Пароль', { exact: true }).fill(password);
    await page.getByRole('button', { name: 'Войти', exact: true }).click();
    await expect(page.getByRole('heading', { name: 'Все треки' })).toBeVisible();
    await expect(page.getByLabel('Сортировка')).toBeVisible();
    await expect(page.getByRole('link', { name: 'Недавно загруженные', exact: true })).toBeVisible();
    expect(await page.locator('html').getAttribute('lang')).toBe('ru');
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
    await page.getByRole('link', { name: 'Недавно загруженные', exact: true }).click();
    await expect(page.getByRole('heading', { name: 'Недавно загруженные' })).toBeVisible();
    await page.getByRole('link', { name: 'Настройки пользователя roomtone-admin' }).click();
    await expect(page.getByRole('heading', { name: 'Музыкальный сервис' })).toBeVisible();
  });
});

test.describe('A browser without an available translation', () => {
  test.use({ locale: 'fr-FR' });
  test('uses the English sign-in screen', async ({ page }) => {
    await page.goto('/tracks');
    await expect(page.getByRole('button', { name: 'Sign in', exact: true })).toBeVisible();
    await expect(page.locator('html')).toHaveAttribute('lang', 'en');
  });
});

test('local phone setup gives network guidance without a loopback login address', async ({page}) => {
  await page.goto('/android');
  await expect(page.getByText(/hostname reachable from your phone/)).toBeVisible();
  await expect(page.locator('.phone-address, .phone-qr')).toHaveCount(0);
});

test('administrator exports only aggregate diagnostics', async ({page}) => {
  await signIn(page, '/settings');
  const download = page.waitForEvent('download');
  await page.getByRole('button', {name:'Export report'}).click();
  const file = await download;
  const report = JSON.parse((await (await import('node:fs/promises')).readFile(await file.path(), 'utf8')));
  expect(Object.keys(report)).toEqual(expect.arrayContaining(['checkedAt', 'version', 'storage', 'state']));
  expect(JSON.stringify(report)).not.toMatch(/roomtone-admin|fileName|recentFailures|token|password/i);
});
