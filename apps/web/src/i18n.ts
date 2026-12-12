import english from './locales/en';

type MessageKey = keyof typeof english.messages;
type PluralKey = keyof typeof english.plurals;
type PluralForms = Partial<Record<Intl.LDMLPluralRule, string>> & { other: string };
type Placeholder<Text extends string> =
  Text extends `${string}{${infer Name}}${infer Rest}` ? Name | Placeholder<Rest> : never;
type MessageArguments<Key extends MessageKey> = [Placeholder<(typeof english.messages)[Key]>] extends [never]
  ? []
  : [values: Record<Placeholder<(typeof english.messages)[Key]>, string | number>];

export type TranslationCatalog = {
  messages: Partial<Record<MessageKey, string>>;
  plurals?: Partial<Record<PluralKey, PluralForms>>;
  errors?: Readonly<Record<string, string>>;
};

const fallback = 'en';
const additional = import.meta.glob<TranslationCatalog>(['./locales/*.ts', '!./locales/en.ts'], {
  import: 'default',
});
const loaders: Record<string, () => Promise<TranslationCatalog>> = Object.fromEntries(Object.entries(additional).map(([path, load]) => [
  path.slice('./locales/'.length, -'.ts'.length), load,
]));

function localePreference(preferences: readonly string[], available: Record<string, unknown>) {
  for (const preference of preferences) {
    let requested: Intl.Locale;
    try {
      requested = new Intl.Locale(preference);
    } catch (error) {
      if (!(error instanceof RangeError)) throw error;
      continue;
    }
    const parts = requested.baseName.split('-');
    const matches: string[] = [];
    while (parts.length > 0) {
      const language = parts.join('-');
      if (language === fallback || Object.hasOwn(available, language)) matches.push(language);
      parts.pop();
    }
    if (matches.length > 0) return { locale: requested.toString(), languages: matches };
  }
  return { locale: fallback, languages: [fallback] };
}

function interpolate(message: string, values: Record<string, string | number>) {
  return message.replace(/\{([a-zA-Z][a-zA-Z0-9]*)\}/g, (placeholder, key: string) =>
    Object.hasOwn(values, key) ? String(values[key]) : placeholder);
}

export function createTranslator(preferences: readonly string[], available: Record<string, TranslationCatalog> = {}) {
  const { locale, languages } = localePreference(preferences, available);
  const localCatalogs = languages.filter((language) => language !== fallback).map((language) => available[language]!);
  const number = new Intl.NumberFormat(locale);
  const rules = new Intl.PluralRules(locale);
  const englishRules = new Intl.PluralRules(fallback);

  function t<Key extends MessageKey>(key: Key, ...[values]: MessageArguments<Key>): string {
    const translated = localCatalogs.find((catalog) => catalog.messages[key] !== undefined)?.messages[key];
    return interpolate(translated ?? english.messages[key], values ?? {});
  }

  function plural(count: number, key: PluralKey): string {
    const translated = localCatalogs.find((catalog) => catalog.plurals?.[key])?.plurals?.[key];
    const forms: PluralForms = translated ?? english.plurals[key];
    const category = (translated ? rules : englishRules).select(count);
    return interpolate(forms[category] ?? forms.other, { count: number.format(count) });
  }

  function problemMessage(code: string): string | undefined {
    return localCatalogs.find((catalog) => catalog.errors && Object.hasOwn(catalog.errors, code))?.errors?.[code];
  }

  return { locale, language: languages[0]!, t, plural, problemMessage };
}

export let { locale, t, plural, problemMessage } = createTranslator([]);

export async function initializeLocale(preferences: readonly string[]) {
  const selection = localePreference(preferences, loaders);
  const entries = await Promise.all(selection.languages.filter((language) => language !== fallback).map(async (language) => {
    try {
      return [language, await loaders[language]!()] as const;
    } catch {
      // An unavailable optional catalog must not prevent the app from opening.
      return undefined;
    }
  }));
  const translator = createTranslator([selection.locale], Object.fromEntries(entries.filter((entry) => entry !== undefined)));
  ({ locale, t, plural, problemMessage } = translator);
  return translator.language;
}
