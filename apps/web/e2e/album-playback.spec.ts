import { expect, test } from '@playwright/test';
import type { Playlist, Track } from '../src/api';

declare global {
  interface Window { overlapped?: boolean; measuredGain?: GainNode; measuredSignal?: AnalyserNode }
}

function wav(frequency: number, level: number) {
  const rate = 16000, frames = rate * 5;
  const data = Buffer.alloc(44 + frames * 2);
  data.write('RIFF'); data.writeUInt32LE(data.length - 8, 4); data.write('WAVEfmt ', 8);
  data.writeUInt32LE(16, 16); data.writeUInt16LE(1, 20); data.writeUInt16LE(1, 22);
  data.writeUInt32LE(rate, 24); data.writeUInt32LE(rate * 2, 28); data.writeUInt16LE(2, 32);
  data.writeUInt16LE(16, 34); data.write('data', 36); data.writeUInt32LE(frames * 2, 40);
  for (let i = 0; i < frames; i++) data.writeInt16LE(Math.round(level * Math.sin(i * 2 * Math.PI * frequency / rate)), 44 + i * 2);
  return data;
}

test('library and artist queues, playlist uploads, batch selection, personal radio and crossfade', async ({page}) => {
  test.setTimeout(180_000);
  await page.addInitScript(() => {
    const levels: {gain: GainNode; analyser: AnalyserNode}[] = [];
    setInterval(() => {
      const audible = levels.filter(({gain,analyser}) => {
        if (gain.gain.value <= 0.001) return false;
        const samples=new Float32Array(analyser.fftSize);
        analyser.getFloatTimeDomainData(samples);
        return Math.max(...samples)>0.001;
      });
      if (audible.length >= 2) window.overlapped=true;
    },50);
    const original = AudioContext.prototype.createGain;
    AudioContext.prototype.createGain = function () {
      const gain = original.call(this);
      window.measuredGain = gain;
      window.measuredSignal = this.createAnalyser();
      gain.connect(window.measuredSignal);
      levels.push({gain,analyser:window.measuredSignal});
      return gain;
    };
  });
  const output = () => page.evaluate(() => {
    const analyser = window.measuredSignal;
    if (!analyser) return 0;
    const signal = new Float32Array(analyser.fftSize);
    analyser.getFloatTimeDomainData(signal);
    return Math.max(...signal);
  });
  await page.goto('/');
  await page.getByLabel('Username', {exact: true}).fill('roomtone-admin');
  await page.getByLabel('Password', {exact: true}).fill(process.env.ROOMTONE_TEST_PASSWORD ?? 'Roomtone-e2e-28!');
  await page.getByRole('button', {name: 'Sign in', exact: true}).click();
  const playAll = page.getByRole('button', { name: 'Play all tracks' });
  await playAll.click();
  const tracks: Track[] = await (await page.request.get('/api/v1/tracks/selection')).json();
  const queue = () => page.evaluate(() => JSON.parse(localStorage.getItem('roomtone:player:v1:roomtone-admin') ?? '{}').state?.tracks as Track[]);
  await expect.poll(async () => (await queue())?.length).toBe(tracks.length);

  const artist = tracks.find(t => t.artist === 'Mara Vale')!;
  await page.goto('/artists/' + artist.artistId);
  const artistTracks = await (await page.request.get('/api/v1/tracks/selection?artistId=' + artist.artistId)).json() as Track[];
  const songs = page.getByRole('region', {name:'All tracks', exact:true});
  await expect(songs.locator('.track-title')).toHaveText(artistTracks.map(t => t.title));
  await page.getByRole('button', {name:'Albums', exact:true}).click();
  await expect(page.getByRole('region', {name:'Albums', exact:true}).getByRole('link').first()).toBeVisible();
  await page.getByRole('button', {name:'All tracks', exact:true}).click();
  await playAll.click();
  await expect.poll(async () => (await queue())?.map(t => t.id)).toEqual(artistTracks.map(t => t.id));
  const last = artistTracks.length - 1;
  expect(last).toBeGreaterThan(0);
  await songs.locator('.track-title').nth(last).click();
  await expect.poll(() => page.evaluate(() => JSON.parse(localStorage.getItem('roomtone:player:v1:roomtone-admin')!).state.index)).toBe(last);
  expect((await queue()).map(t => t.id)).toEqual(artistTracks.map(t => t.id));

  await page.goto('/imports');
  await page.getByLabel('Playlist for all files').selectOption('new');
  const title = 'Batch ' + Date.now();
  await page.getByLabel('Playlist name').fill(title);
  const hz = 300 + Math.floor(Math.random() * 4000);
  await page.locator('input[type=file]').setInputFiles([
    {name: 'Test quiet.wav', mimeType:'audio/wav', buffer: wav(hz, 400)},
    {name: 'Test loud.wav', mimeType:'audio/wav', buffer: wav(hz, 4000)},
  ]);
  let playlist: Playlist | undefined;
  await expect.poll(async () => {
    const list = await (await page.request.get('/api/v1/playlists')).json() as Playlist[];
    playlist = list.find(p => p.name === title);
    return playlist?.trackCount;
  }, {timeout: 100_000}).toBe(2);

  const playlistTracks = async (): Promise<Track[]> => (await (await page.request.get('/api/v1/playlists/' + playlist!.id)).json()).tracks;
  await expect.poll(async () => (await playlistTracks()).every(t => t.gainDb !== undefined), { timeout: 90_000 }).toBe(true);
  const measured = await playlistTracks();
  const quiet = measured.reduce((a,b) => a.gainDb! > b.gainDb! ? a : b);
  await page.goto('/tracks/' + quiet.id);
  await page.getByRole('main').getByRole('button', {name:'Play',exact:true}).click();
  await expect.poll(() => page.evaluate(() => window.measuredGain?.gain.value)).toBeCloseTo(10 ** (quiet.gainDb! / 20), 3);
  await expect.poll(output).toBeGreaterThan(0.01);
  const album = await (await page.request.get('/api/v1/albums/'+quiet.albumId)).json();
  await page.goto('/albums/' + quiet.albumId);
  await page.getByRole('main').getByRole('button', {name:'Play album', exact:true}).click();
  await expect.poll(() => page.evaluate(() => window.measuredGain?.gain.value)).toBeCloseTo(10 ** ((album.tracks[0].albumGainDb ?? album.tracks[0].gainDb ?? 0) / 20), 3);
  await expect.poll(output).toBeGreaterThan(0.001);
  await page.goto('/playlists/' + playlist!.id);
  await page.getByRole('button', {name:'Add tracks',exact:true}).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('searchbox').fill(artist.artist);
  const matches = await dialog.getByRole('checkbox').count();
  expect(matches).toBeGreaterThan(1);
  await dialog.getByRole('button',{name:/Select all matches/}).click();
  await dialog.getByRole('searchbox').fill('zz_no_results_qq');
  await expect(dialog.getByText('No matches', {exact:true})).toBeVisible();
  await dialog.getByRole('button',{name:`Selected ${matches}`,exact:true}).click();
  await expect(dialog.getByRole('checkbox', {checked:true})).toHaveCount(matches);
  const external = tracks.find(t => t.artist !== artist.artist && !measured.some(m => m.id === t.id))!;
  const append = await page.request.post('/api/v1/playlists/' + playlist!.id + '/tracks', {
    headers:{'X-Roomtone-Client':'web'}, data:{ids:[external.id]},
  });
  expect(append.ok()).toBe(true);
  const addSelected = dialog.getByRole('button',{name:`Add selected (${matches})`});
  await addSelected.click();
  await expect(dialog.getByRole('alert')).toBeVisible();
  await expect(addSelected).toBeEnabled();
  await addSelected.click();
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await expect(page.getByRole('button',{name:artist.title,exact:true})).toBeVisible();
  expect((await playlistTracks()).some(track => track.id === external.id)).toBe(true);
  expect((await (await page.request.get('/api/v1/tracks/'+artist.id)).json()).albumId).toBe(artist.albumId);
  await page.getByRole('button',{name:'More actions for '+artist.title}).click();
  await page.getByRole('button',{name:'Play with similar tracks'}).click();
  await expect.poll(async () => (await queue())?.[0]?.id).toBe(artist.id);
  const similar = await queue();
  expect(new Set(similar.map(t => t.id)).size).toBe(similar.length);

  await page.goto('/settings');
  const fade = page.getByRole('switch', {name:/Crossfade/});
  if (!await fade.isChecked()) await fade.click();
  await expect.poll(async () => (await (await page.request.get('/api/v1/settings')).json()).crossfade).toBe(true);
  await page.goto('/playlists/'+playlist!.id);
  await page.getByRole('button',{name:'Play playlist',exact:true}).click();
  await expect.poll(() => page.evaluate(() => window.overlapped), {timeout:14000}).toBe(true);
  await expect.poll(() => page.evaluate(() => JSON.parse(localStorage.getItem('roomtone:player:v1:roomtone-admin')!).state.index)).toBe(1);
  await page.goto('/settings');
  if (await fade.isChecked()) await fade.click();
  await expect.poll(async () => (await (await page.request.get('/api/v1/settings')).json()).crossfade).toBe(false);
  await page.goto('/');
  const daily=await (await page.request.get('/api/v1/mixes/daily')).json() as Track[];
  await page.getByRole('button',{name:/Daily mix/}).click();
  await expect.poll(async () => (await queue()).map(t=>t.id)).toEqual(daily.map(t=>t.id));
  const firstBatch=page.waitForResponse(r=>new URL(r.url()).pathname.endsWith('/mixes/flow'));
  await page.getByRole('button',{name:/My radio/}).click();
  const started = await firstBatch;
  expect(new URL(started.url()).searchParams.get('exclude')).toBe(daily[0]!.id);
  const first=await started.json() as Track[];
  expect(first.map(t=>t.id)).not.toContain(daily[0]!.id);
  await expect.poll(async () => (await queue())[0]?.id).toBe(first[0]?.id);
  const continuation = page.waitForResponse(r => r.url().includes('/mixes/flow?exclude='));
  for (let i=0; i<first.length-2; i++) await page.getByRole('button',{name:'Next track',exact:true}).first().click();
  const following = await (await continuation).json() as Track[];
  expect(following.length).toBeGreaterThan(0);
  await expect.poll(async () => (await queue()).length).toBeGreaterThan(first.length);
  await page.request.delete('/api/v1/playlists/'+playlist!.id,{headers:{'X-Roomtone-Client':'web'}});
});
