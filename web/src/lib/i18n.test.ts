import { describe, expect, test } from "vitest";
import { messages as en } from "./i18n/messages.en";
import { messages as ja } from "./i18n/messages.ja";
import { messages as zhHans } from "./i18n/messages.zh-Hans";
import { messages as zhHant } from "./i18n/messages.zh-Hant";

const dictionaries: Record<string, Record<string, string>> = {
  "zh-Hans": zhHans,
  "zh-Hant": zhHant,
  ja,
  en,
};

function placeholders(value: string): string[] {
  return [...value.matchAll(/\{[^}]+\}/g)].map((match) => match[0]).sort();
}

describe("i18n dictionaries", () => {
  test("share the same key set", () => {
    const keys = Object.keys(zhHans).sort();
    for (const [language, dictionary] of Object.entries(dictionaries)) {
      expect(
        Object.keys(dictionary).sort(),
        `key set differs for ${language}`,
      ).toEqual(keys);
    }
  });

  test("every translation is non-empty and keeps placeholders", () => {
    for (const key of Object.keys(zhHans)) {
      const reference = placeholders(zhHans[key as keyof typeof zhHans]);
      for (const [language, dictionary] of Object.entries(dictionaries)) {
        const value = dictionary[key];
        expect(value, `missing ${key} in ${language}`).toBeTruthy();
        expect(
          placeholders(value),
          `placeholders differ for ${key} in ${language}`,
        ).toEqual(reference);
      }
    }
  });
});
