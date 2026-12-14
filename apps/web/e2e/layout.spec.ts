import { expect, test } from '@playwright/test';

for (const locale of ['ru-RU', 'en-US']) {
  test.describe(locale, () => {
    test.use({ locale, hasTouch: true });
    test('home and settings fit phone, tablet and desktop widths', async ({page}, info) => {
      await page.goto('/');
      await page.locator('#username').fill('roomtone-admin');
      await page.locator('#password').fill(process.env.ROOMTONE_TEST_PASSWORD ?? 'Roomtone-e2e-28!');
      await page.getByRole('button', {name: locale === 'ru-RU' ? 'Войти' : 'Sign in', exact:true}).tap();
      await expect(page.locator('.featured-album')).toBeVisible();
      for (const route of ['home', 'settings']) {
        if (route === 'settings') {
          await page.goto('/settings');
          await expect(page.locator('.quality-profile')).toHaveCount(3);
        }
        await page.evaluate(() => document.fonts.ready);
        for (const width of [320, 360, 390, 768, 1366]) {
          await page.setViewportSize({width, height: 780});
          await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth)).toBe(width);
          if (route === 'settings' && width <= 390) {
            const row = page.locator('.quality-profile').nth(1);
            const hint = await row.locator('small').boundingBox();
            const select = await row.locator('select').boundingBox();
            expect(select!.y).toBeGreaterThanOrEqual(hint!.y + hint!.height);
          }
          if (process.env.ROOMTONE_LAYOUT_SHOTS) {
            await page.screenshot({path: info.outputPath(route + '-' + width + '.png')});
          }
        }
      }
    });
  });
}

test('one album has no duplicate section and search is keyboard accessible at large text size', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 780 });
  await page.route('**/api/v1/home', async route => {
    const response = await route.fetch();
    const home = await response.json();
    await route.fulfill({ response, json: { ...home, newAlbums: home.newAlbums.slice(0, 1) } });
  });
  await page.goto('/');
  await page.locator('#username').fill('roomtone-admin');
  await page.locator('#password').fill(process.env.ROOMTONE_TEST_PASSWORD ?? 'Roomtone-e2e-28!');
  await page.keyboard.press('Enter');
  await expect(page.locator('.featured-album')).toBeVisible();
  await expect(page.getByRole('heading', { name: 'Recently added' })).toHaveCount(0);
  await page.evaluate(() => { document.documentElement.style.fontSize = '125%'; });
  await page.keyboard.press('Control+k');
  await expect(page.locator('.search-field input')).toBeFocused();
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth)).toBe(320);
});
