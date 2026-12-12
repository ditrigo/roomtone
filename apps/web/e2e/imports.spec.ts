import { expect, test } from '@playwright/test';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

test('upload originals, retry a failed file, search and play', async ({page}) => {
  const dir = mkdtempSync(join(tmpdir(), 'roomtone-import-'));
  const title = 'Station ' + Date.now();
  try {
    const file = join(dir, 'first.flac');
    execFileSync('ffmpeg', ['-nostdin', '-loglevel', 'error', '-f', 'lavfi', '-i', 'sine=frequency=440:duration=12',
      '-metadata', 'title=' + title, '-metadata', 'artist=Roomtone Fixture', '-metadata', 'album=First upload', file]);
    await page.goto('/');
    await page.getByLabel('Username', {exact:true}).fill('roomtone-admin');
    await page.getByLabel('Password', {exact:true}).fill(process.env.ROOMTONE_TEST_PASSWORD ?? 'Roomtone-e2e-28!');
    await page.getByRole('button', {name:'Sign in', exact:true}).click();
    if (process.env.ROOMTONE_EXPECT_EMPTY) await expect(page.getByRole('heading', {name:'Your library is empty'})).toBeVisible();
    await page.getByRole('link', {name:'Add music', exact:true}).last().click();
    const destination = page.getByLabel('Playlist for all files');
    const chooseFiles = page.getByRole('button', {name:'Choose audio files'});
    await destination.selectOption('new');
    await expect(chooseFiles).toBeDisabled();
    await destination.selectOption('');
    await expect(chooseFiles).toBeEnabled();
    const dropped = await page.evaluateHandle(() => {
      const transfer = new DataTransfer();
      transfer.items.add(new File(['bad'], 'broken.flac', {type:'audio/flac'}));
      return transfer;
    });
    await page.locator('.upload-picker').dispatchEvent('drop', {dataTransfer:dropped});
    await dropped.dispose();
    const selected = page.getByRole('region', {name:'Selected files'});
    const bad = selected.getByRole('listitem').filter({hasText:'broken.flac'});
    await expect(bad.getByRole('alert')).toContainText('damaged');
    const chooser = page.waitForEvent('filechooser');
    await chooseFiles.click();
    await (await chooser).setFiles({name:'first.flac', mimeType:'audio/flac', buffer:readFileSync(file)});
    const good = selected.getByRole('listitem').filter({hasText:'first.flac'});
    await expect(async () => {
      if (await good.getByText('Connection lost.', {exact:false}).isVisible()) {
        await good.getByRole('button', {name:'Retry upload'}).click();
      }
      await expect(good.getByRole('link', {name:'Import details'})).toBeVisible({timeout:2500});
    }).toPass({timeout:20000});
    const resultPath = await good.getByRole('link', {name:'Import details'}).getAttribute('href');
    await bad.getByRole('button', {name:'Retry upload'}).click();
    await expect(bad.getByRole('alert')).toContainText('damaged');
    await expect(good.getByRole('link', {name:'Import details'})).toHaveAttribute('href', resultPath!);
    await good.getByRole('link', {name:'Import details'}).click();
    await expect(page.getByRole('button', {name:title, exact:true})).toBeVisible({timeout:40000});
    await page.getByLabel('Search your library').fill(title);
    await page.getByRole('button', {name:'Play ' + title, exact:true}).click();
    const position = page.getByRole('region', {name:'Music player'}).getByLabel('Playback position');
    await expect.poll(async () => Number(await position.inputValue())).toBeGreaterThan(800);
  } finally { rmSync(dir, {recursive:true, force:true}); }
});
