import { readFileSync } from 'node:fs';
import { expect, test } from 'vitest';
import ts from 'typescript';

// Preserve literal types from the shared JSON when checking OpenAPI unions.
test('shared response examples satisfy generated Web types', () => {
  const fixtures = { 'native-session': 'NativeSessionResponse', playback: 'Playback', import: 'ImportResult' };
  const code = Object.entries(fixtures).map(([name, schema]) =>
    `(${readFileSync(`../../contracts/examples/${name}.json`, 'utf8')}) satisfies components['schemas']['${schema}'];`,
  ).join('\n');
  const options = { strict: true, noEmit: true, skipLibCheck: true, types: [] };
  const host = ts.createCompilerHost(options);
  const read = host.readFile;
  host.readFile = (name) => name === 'examples.ts'
    ? readFileSync('src/generated/api.ts', 'utf8') + '\n' + code : read(name);
  const program = ts.createProgram(['examples.ts'], options, host);
  expect(ts.getPreEmitDiagnostics(program).map(d => d.messageText)).toEqual([]);
});
