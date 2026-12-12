import { expect, test } from 'vitest';
import { phoneAddressAvailable } from './phone-address';

test.each(['https://localhost', 'https://127.0.0.1:18443', 'https://[::1]', 'http://music.test'])(
  'does not offer %s as a phone login address', (address) => expect(phoneAddressAvailable(new URL(address))).toBe(false),
);

test('allows a network HTTPS origin', () => {
  expect(phoneAddressAvailable(new URL('https://music.test:8443'))).toBe(true);
});
