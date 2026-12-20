// Sorts display names by a Latin reading key so Latin, Chinese and Japanese
// names share one A–Z order instead of being separated by script. Han
// characters are read as Hanyu Pinyin, kana as Hepburn romaji, and Latin text
// keeps its letters. The first letter of the key is the bucket a name is
// listed under; names without a letter are listed after Z.

import { pinyin } from "pinyin-pro";
import { toRomaji } from "wanakana";

const collator = new Intl.Collator("en");

const HAN = /\p{Script=Han}/u;
const KANA = /[\p{Script=Hiragana}\p{Script=Katakana}]/u;
const LATIN = /\p{Script=Latin}/u;
const WORD = /[\p{L}\p{N}]/u;
// Split a name into same-script runs so each conversion sees its own text.
const RUNS =
  /[\p{Script=Han}]+|[\p{Script=Hiragana}\p{Script=Katakana}]+|[\p{Script=Latin}\p{N}]+|[\p{L}\p{N}]+|[^\p{L}\p{N}]+/gu;
const AFTER_Z = 26;

// Latin letters that NFKD does not split into a base letter plus marks.
const LATIN_FOLDS = new Map<string, string>([
  ["æ", "ae"],
  ["œ", "oe"],
  ["ø", "o"],
  ["ß", "ss"],
  ["ð", "d"],
  ["þ", "th"],
  ["ł", "l"],
  ["đ", "d"],
  ["ı", "i"],
  ["ŋ", "ng"],
]);

function hanReading(run: string): string {
  // Surname priority keeps names such as 曾, 单 or 解 in their spoken form.
  // The library cannot tell a person from a brand, so the priority applies to
  // the head of each run.
  return pinyin(run, {
    toneType: "none",
    type: "array",
    mode: "surname",
    surname: "head",
    v: true,
  })
    .join("")
    .toLowerCase()
    .replace(/[^a-z]/g, "");
}

function kanaReading(run: string): string {
  return toRomaji(run)
    .toLowerCase()
    .replace(/[^a-z]/g, "");
}

function latinReading(run: string): string {
  let reading = "";
  for (const char of run
    .toLowerCase()
    .normalize("NFKD")
    .replace(/\p{M}/gu, "")) {
    reading += LATIN_FOLDS.get(char) ?? char;
  }
  return reading.replace(/[^a-z0-9]/g, "");
}

function readingOf(name: string): string {
  let reading = "";
  for (const run of name.normalize("NFKC").match(RUNS) ?? []) {
    if (HAN.test(run)) reading += hanReading(run);
    else if (KANA.test(run)) reading += kanaReading(run);
    else if (LATIN.test(run)) reading += latinReading(run);
    // Other scripts have no reading; keep them so the collator can still
    // place them instead of dropping the name into one bucket key.
    else if (WORD.test(run)) reading += run.toLowerCase();
  }
  return reading;
}

function bucketOf(reading: string): string {
  const first = reading[0];
  return first && first >= "a" && first <= "z" ? first.toUpperCase() : "#";
}

function bucketOrder(bucket: string): number {
  return bucket === "#" ? AFTER_Z : bucket.charCodeAt(0) - 65;
}

// Returns a sorted copy; the caller's list keeps its original order.
export function sortByInitial<T>(
  items: readonly T[],
  nameOf: (item: T) => string,
): T[] {
  return items
    .map((item) => {
      const name = nameOf(item);
      const reading = readingOf(name);
      return { item, name, reading, bucket: bucketOf(reading) };
    })
    .sort((a, b) => {
      if (a.bucket !== b.bucket)
        return bucketOrder(a.bucket) - bucketOrder(b.bucket);
      return (
        collator.compare(a.reading, b.reading) ||
        collator.compare(a.name, b.name) ||
        (a.name < b.name ? -1 : a.name > b.name ? 1 : 0)
      );
    })
    .map((entry) => entry.item);
}
