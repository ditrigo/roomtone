export function phoneAddressAvailable({protocol, hostname}: Pick<Location, 'protocol' | 'hostname'>) {
  return protocol === 'https:' && !/^(?:localhost\.?|127(?:\.\d+){3}|\[::1\]|0\.0\.0\.0)$/i.test(hostname);
}
