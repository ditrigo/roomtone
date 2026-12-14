import { copyFile, mkdir, readdir, readFile, writeFile } from 'node:fs/promises';

const lock = JSON.parse(await readFile('package-lock.json', 'utf8'));
const sections = ['Roomtone Web third-party notices'];
const noticeName = /^(license|licence|notice|copyright|copying|ofl)([._ -].*)?$/i;

for (const [directory, component] of Object.entries(lock.packages)) {
  if (!directory.startsWith('node_modules/') || component.dev) continue;
  const name = component.name ?? directory.split('node_modules/').at(-1);
  const files = (await readdir(directory, { withFileTypes: true })).filter((file) => file.isFile() && noticeName.test(file.name));
  const heading = `${name} ${component.version} (${component.license ?? 'see notice'})`;
  const lines = await Promise.all(files.map((file) => readFile(`${directory}/${file.name}`, 'utf8')));
  sections.push([heading, ...lines.map((line) => line.trimEnd())].join('\n\n'));
}

await writeFile('dist/third-party-web.txt', sections.join('\n\n---\n\n') + '\n');

await mkdir('dist/licenses', { recursive: true });
await copyFile('../../LICENSE', 'dist/licenses/AGPL-3.0.txt');
