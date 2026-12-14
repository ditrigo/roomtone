import { describe, expect, it } from 'vitest';
import { createTranslator, type TranslationCatalog } from './i18n';
import english from './locales/en';
import russianCatalog from './locales/ru';

describe('UI language', () => {
  it('selects a supported browser preference and otherwise uses English', () => {
    const russian = createTranslator(['fr-CA', 'ru-KZ', 'en-US'], { ru: russianCatalog });
    expect(russian.language).toBe('ru');
    expect(russian.locale).toBe('ru-KZ');
    expect(russian.t('app.signInButton')).toBe('Войти');
    const fallback = createTranslator(['invalid_tag', 'ja-JP']);
    expect(fallback.locale).toBe('en');
    expect(fallback.t('app.signInButton')).toBe('Sign in');
  });

  it('uses the parent language and English for missing regional messages', () => {
    const russian = createTranslator(['ru-KZ'], {
      ru: { messages: { 'app.signInButton': 'Войти' } },
      'ru-KZ': { messages: { 'common.playTitle': 'Песня: {title}' } },
    });
    expect(russian.t('app.signInButton')).toBe('Войти');
    expect(russian.t('common.playTitle', { title: 'R&B {title}' })).toBe('Песня: R&B {title}');
    expect(russian.t('common.dismissMessage')).toBe('Dismiss message');
    expect(russian.plural(21, 'track')).toBe('21 tracks');
  });

  it('uses Russian plural categories and translates known problem codes', () => {
    const russian = createTranslator(['ru'], { ru: russianCatalog });
    expect([1, 2, 5, 11, 21].map((count) => russian.plural(count, 'track'))).toEqual([
      '1 трек', '2 трека', '5 треков', '11 треков', '21 трек',
    ]);
    expect(russian.problemMessage('pairing_code')).toBe('Введите шесть цифр с экрана вашего телефона.');
    expect(russian.problemMessage('unknown_code')).toBeUndefined();
    expect(russian.problemMessage('toString')).toBeUndefined();
  });
});

const translations = import.meta.glob<TranslationCatalog>(['./locales/*.ts', '!./locales/en.ts'], {
  eager: true,
  import: 'default',
});
const placeholders = (message: string) => [...new Set(message.match(/\{[a-zA-Z][a-zA-Z0-9]*\}/g) ?? [])].sort();

for (const [file, catalog] of Object.entries(translations)) {
  it(`${file} keeps the parameters of the English messages`, () => {
    for (const [key, translated] of Object.entries(catalog.messages)) {
      const base = english.messages[key as keyof typeof english.messages];
      expect(placeholders(translated), key).toEqual(placeholders(base));
    }
    for (const [key, forms] of Object.entries(catalog.plurals ?? {})) {
      const base = english.plurals[key as keyof typeof english.plurals].other;
      for (const [category, translated] of Object.entries(forms)) {
        expect(placeholders(translated), `${key}.${category}`).toEqual(placeholders(base));
      }
    }
  });
}
