import { execFileSync, spawnSync } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import { expect, test } from '@playwright/test';

test('pair a phone from the rendered QR code and revoke its session', async ({ page, request, baseURL }) => {
  test.skip(!process.env.CI && spawnSync('zbarimg', ['--version']).error !== undefined,
    'Install zbarimg to decode the sign-in image');
  const server = new URL(baseURL!).origin;
  // Present a LAN origin to the UI and route it only to the isolated TLS fixture.
  const origin = 'https://music.test';
  await page.route(origin + '/**', async route => {
    const req = route.request();
    const url = new URL(req.url());
    const headers = await req.allHeaders();
    delete headers.host;
    if (headers.origin) headers.origin = server;
    const response = await route.fetch({ url: server + url.pathname + url.search, headers });
    await route.fulfill({ response });
  });
  await page.goto(origin);
  await page.locator('#username').fill('roomtone-admin');
  await page.locator('#password').fill(process.env.ROOMTONE_TEST_PASSWORD ?? 'Roomtone-e2e-28!');
  await page.keyboard.press('Enter');
  await expect(page.locator('.player-bar')).toBeVisible();
  await page.goto(origin + '/android');
  await page.getByRole('button', { name: 'Create sign-in QR code' }).click();
  const image = page.getByRole('img', { name: 'One-time sign-in QR code' });
  await expect(image).toBeVisible();
  const payload = (await image.getAttribute('src'))?.split(',')[1];
  if (!payload) throw new Error('Expected an embedded QR code');
  const input = Buffer.from(payload, 'base64');
  const link = new URL(execFileSync('zbarimg', ['-q', '--raw', '-'], { input }).toString().trim());
  expect(link.origin + link.pathname).toBe(origin + '/android');
  const data = { id: new URLSearchParams(link.hash.slice(1)).get('pair'), proof: randomBytes(32).toString('base64url') };
  const device = 'Test phone ' + randomBytes(5).toString('hex');
  const headers = { 'X-Roomtone-Client': 'android' };
  const claim = await request.post('/api/v1/pairing/claim', { headers, data: { ...data, device } });
  expect(claim.status()).toBe(200);
  await page.locator('#phone-code').fill((await claim.json()).code);
  await page.getByRole('button', { name: 'Confirm phone' }).click();
  await expect(page.getByRole('status')).toBeVisible();
  const reply = await request.post('/api/v1/pairing/redeem', { headers, data });
  expect(reply.status()).toBe(201);
  const auth = { ...headers, Authorization: 'Bearer ' + (await reply.json()).token };
  const session = () => request.get('/api/v1/session', { headers: auth });
  expect((await session()).status()).toBe(200);
  await page.goto(origin + '/settings');
  await page.locator('.setting-row').filter({ hasText: device }).getByRole('button').click();
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('button', { name: 'Revoke access' }).click();
  await expect(dialog).toBeHidden();
  expect((await session()).status()).toBe(401);
});
