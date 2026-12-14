import { expect, test } from '@playwright/test';

test('play the restored original on the replacement server', async ({page}) => {
  const title = process.env.ROOMTONE_RECOVERY_TITLE;
  test.skip(!title, 'scripts/test-recovery.py runs this check on the restored server');
  await page.goto('/');
  await page.getByLabel('Username', {exact:true}).fill('roomtone-admin');
  await page.getByLabel('Password', {exact:true}).fill(process.env.ROOMTONE_TEST_PASSWORD ?? 'Roomtone-e2e-28!');
  await page.getByRole('button', {name:'Sign in', exact:true}).click();
  await page.getByLabel('Search your library').fill(title!);
  await page.getByRole('button', {name:'Play ' + title, exact:true}).click();
  const player = page.getByRole('region', {name:'Music player'});
  await expect(player.getByRole('button', {name:'Pause', exact:true})).toBeVisible();
  await expect.poll(async () => Number(await player.getByLabel('Playback position').inputValue())).toBeGreaterThan(500);
});
