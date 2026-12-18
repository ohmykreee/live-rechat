#!/usr/bin/env node
/**
 * Bump the application version and keep every build-time default in sync.
 *
 * Version definitions are matched by pattern, never by line number:
 *   internal/version/version.go
 *   web/package.json
 *   Dockerfile
 *   scripts/build-ci.sh
 *   scripts/build.sh
 *   scripts/build.ps1
 *
 * README.md, docs/README.en.md and every Markdown file under docs/dev are
 * scanned for references to the current version and updated.
 *
 * Usage:
 *   node scripts/bump-version.mjs
 *   node scripts/bump-version.mjs --set 1.2.3
 *   node scripts/bump-version.mjs --set v1.2.3 --dry-run
 *   node scripts/bump-version.mjs --check
 */

import { existsSync, readFileSync, readdirSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import process from 'node:process';
import { createInterface } from 'node:readline/promises';
import { fileURLToPath } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

const SEMVER =
  /^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-((?:0|[1-9]\d*|\d*[A-Za-z-][0-9A-Za-z-]*)(?:\.(?:0|[1-9]\d*|\d*[A-Za-z-][0-9A-Za-z-]*))*))?(?:\+([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?$/;

// Each rule matches the assignment that carries the version. Every pattern has
// the same three groups: text before the version, the version, and text after
// it. A definition must match exactly one place in its file.
const DEFINITIONS = [
  // Go fallback used by `go build` and `go run`.
  { file: 'internal/version/version.go', pattern: /(Version\s*=\s*")([^"]+)(")/g },
  // Package manifest read by pnpm and the frontend tooling.
  { file: 'web/package.json', pattern: /(^[ \t]*"version"[ \t]*:[ \t]*")([^"]+)(")/gm },
  // Container build default, overridden by the release workflow with the tag.
  { file: 'Dockerfile', pattern: /(^ARG[ \t]+VERSION[ \t]*=[ \t]*)([^\s#]+)()/gm },
  // Nightly fallbacks used when the commit carries no version tag.
  { file: 'scripts/build-ci.sh', pattern: /(^VERSION=")([^"]+)(")/gm },
  { file: 'scripts/build.sh', pattern: /(VERSION="\$\{1:-)([^}]+)(\}")/g },
  { file: 'scripts/build.ps1', pattern: /(\[string\][ \t]*\$Version[ \t]*=[ \t]*")([^"]+)(")/g },
];

// Documents that quote the version and are updated with it.
const FIXED_DOCUMENTS = ['README.md', 'docs/README.en.md'];
const DEV_DOCS_DIR = path.join('docs', 'dev');

let prompt = null;

function usage() {
  console.log(`Usage: node scripts/bump-version.mjs [options]

Bump the application version in every default a build reads, and update the
version references in README.md, docs/README.en.md and docs/dev/*.md.

Options:
  --set <version>  skip the prompt (1.2.3, v1.2.3, patch, minor, or major)
  --dry-run        print the planned edits without writing
  --yes, -y        skip the confirmation prompt
  --check          check version definitions; write nothing
  --help, -h       show this help

Examples:
  node scripts/bump-version.mjs
  node scripts/bump-version.mjs --set v1.2.3 --dry-run
  node scripts/bump-version.mjs --check`);
}

function parseOptions(argv) {
  const options = { set: null, check: false, dryRun: false, yes: false, help: false };
  for (let index = 0; index < argv.length; index++) {
    const arg = argv[index];
    if (arg === '--') continue;
    if (arg === '--check') {
      options.check = true;
    } else if (arg === '--dry-run') {
      options.dryRun = true;
    } else if (arg === '--yes' || arg === '-y') {
      options.yes = true;
    } else if (arg === '--help' || arg === '-h') {
      options.help = true;
    } else if (arg === '--set') {
      options.set = argv[++index] ?? '';
      if (!options.set) throw new Error('--set requires a version');
    } else if (arg.startsWith('--set=')) {
      options.set = arg.slice('--set='.length);
      if (!options.set) throw new Error('--set requires a version');
    } else if (!arg.startsWith('-')) {
      if (options.set) throw new Error(`unexpected extra version: ${arg}`);
      options.set = arg;
    } else {
      throw new Error(`unknown argument: ${arg}`);
    }
  }
  if (options.check && (options.set || options.dryRun || options.yes)) {
    throw new Error('--check cannot be combined with --set, --dry-run or --yes');
  }
  return options;
}

function readText(relative) {
  try {
    return readFileSync(path.join(root, relative), 'utf8');
  } catch (error) {
    throw new Error(`cannot read ${relative}: ${error.message}`);
  }
}

function escapeRegExp(value) {
  return String(value).replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

function parseVersion(value, source = 'version') {
  const raw = String(value ?? '').trim().replace(/^v/i, '');
  const match = SEMVER.exec(raw);
  if (!match) throw new Error(`${source} is not a valid semver: ${JSON.stringify(value)}`);
  return {
    raw,
    major: Number(match[1]),
    minor: Number(match[2]),
    patch: Number(match[3]),
    prerelease: match[4] || null,
    build: match[5] || null,
  };
}

function compareVersions(left, right) {
  for (const key of ['major', 'minor', 'patch']) {
    if (left[key] !== right[key]) return left[key] < right[key] ? -1 : 1;
  }
  if (!left.prerelease && !right.prerelease) return 0;
  if (!left.prerelease) return 1;
  if (!right.prerelease) return -1;
  const leftParts = left.prerelease.split('.');
  const rightParts = right.prerelease.split('.');
  for (let index = 0; index < Math.max(leftParts.length, rightParts.length); index++) {
    if (leftParts[index] === undefined) return -1;
    if (rightParts[index] === undefined) return 1;
    const leftNumeric = /^\d+$/.test(leftParts[index]);
    const rightNumeric = /^\d+$/.test(rightParts[index]);
    if (leftNumeric && rightNumeric) {
      const difference = Number(leftParts[index]) - Number(rightParts[index]);
      if (difference !== 0) return difference < 0 ? -1 : 1;
    } else if (leftNumeric) {
      return -1;
    } else if (rightNumeric) {
      return 1;
    } else if (leftParts[index] !== rightParts[index]) {
      return leftParts[index] < rightParts[index] ? -1 : 1;
    }
  }
  return 0;
}

// Match a whole version, including an optional `v`, without catching longer
// numbers or prerelease/build suffixes.
function versionPattern(version) {
  return new RegExp(
    `(?<![\\w.])v?${escapeRegExp(version)}(?![\\w])(?!\\.[0-9])(?!-[0-9A-Za-z])(?!\\+[0-9A-Za-z])`,
    'g',
  );
}

function countVersionOccurrences(text, version) {
  return [...text.matchAll(versionPattern(version))].length;
}

function readDefinition(text, definition) {
  const matches = [...text.matchAll(definition.pattern)];
  if (matches.length !== 1) {
    throw new Error(`${definition.file}: expected exactly one version definition, found ${matches.length}`);
  }
  return matches[0][2];
}

function replaceDefinition(text, definition, version) {
  const matches = [...text.matchAll(definition.pattern)];
  if (matches.length !== 1) {
    throw new Error(`${definition.file}: expected exactly one version definition, found ${matches.length}`);
  }
  const match = matches[0];
  const replacement = `${match[1]}${version}${match[3]}`;
  return text.slice(0, match.index) + replacement + text.slice(match.index + match[0].length);
}

function walkMarkdown(directory) {
  if (!existsSync(directory)) return [];
  const files = [];
  for (const entry of readdirSync(directory, { withFileTypes: true })) {
    const absolute = path.join(directory, entry.name);
    if (entry.isDirectory()) {
      files.push(...walkMarkdown(absolute));
    } else if (entry.isFile() && entry.name.endsWith('.md')) {
      files.push(absolute);
    }
  }
  return files.sort();
}

function collectDocuments() {
  const files = FIXED_DOCUMENTS.slice();
  for (const absolute of walkMarkdown(path.join(root, DEV_DOCS_DIR))) {
    files.push(path.relative(root, absolute).split(path.sep).join('/'));
  }
  return [...new Set(files)];
}

function loadState() {
  const definitions = DEFINITIONS.map((definition) => {
    const text = readText(definition.file);
    return { ...definition, text, version: readDefinition(text, definition) };
  });
  const version = definitions[0].version;
  const documents = collectDocuments().map((file) => {
    const text = readText(file);
    return { file, text, count: countVersionOccurrences(text, version) };
  });
  return { version, definitions, documents };
}

function clip(value, max = 180) {
  const text = String(value).replace(/\s+/g, ' ').trim();
  return text.length > max ? `${text.slice(0, max - 1)}…` : text;
}

function printVersionDefinitions(state) {
  console.log(`Version definitions (expected ${state.version}):`);
  for (const entry of state.definitions) {
    const ok = entry.version === state.version;
    const suffix = ok ? entry.version : `${entry.version} (expected ${state.version})`;
    console.log(`  ${ok ? '✓' : '✗'} ${entry.file}: ${suffix}`);
  }
}

function printCheck(state) {
  printVersionDefinitions(state);
  console.log(`\nDocuments (project version ${state.version}):`);
  for (const document of state.documents) {
    const label = document.count === 1 ? 'reference' : 'references';
    console.log(`  ${document.count === 0 ? '·' : '•'} ${document.file}: ${document.count} ${label}`);
  }
}

function printLineDiff(edit, maxRows = 12) {
  const before = edit.before.split('\n');
  const after = edit.after.split('\n');
  const rows = [];
  for (let index = 0; index < before.length; index++) {
    if (before[index] !== after[index]) rows.push({ line: index + 1, before: before[index], after: after[index] });
  }
  for (const row of rows.slice(0, maxRows)) {
    console.log(`    ${row.line} - ${clip(row.before, 200)}`);
    console.log(`    ${' '.repeat(String(row.line).length)} + ${clip(row.after, 200)}`);
  }
  if (rows.length > maxRows) console.log(`    ... ${rows.length - maxRows} more line(s)`);
}

function printPlan(state, nextVersion, plan) {
  console.log(`Version ${state.version} -> ${nextVersion}\n`);
  console.log('Version definitions:');
  for (const edit of plan.filter((entry) => entry.kind === 'definition')) {
    console.log(`  • ${edit.file}`);
    printLineDiff(edit, 4);
  }
  console.log('\nDocuments:');
  for (const edit of plan.filter((entry) => entry.kind === 'document')) {
    if (edit.count === 0) {
      console.log(`  · ${edit.file}: no ${state.version} references`);
      continue;
    }
    console.log(`  • ${edit.file}: ${edit.count} reference${edit.count === 1 ? '' : 's'}`);
    printLineDiff(edit);
  }
  console.log('');
}

function buildPlan(state, nextVersion) {
  const plan = [];
  for (const entry of state.definitions) {
    const after = replaceDefinition(entry.text, entry, nextVersion);
    if (after === entry.text) throw new Error(`${entry.file}: replacement produced no change`);
    plan.push({ kind: 'definition', file: entry.file, before: entry.text, after, count: 1 });
  }
  for (const document of state.documents) {
    const after = document.text.replace(versionPattern(state.version), (match) =>
      match.startsWith('v') ? `v${nextVersion}` : nextVersion,
    );
    plan.push({ kind: 'document', file: document.file, before: document.text, after, count: document.count });
  }
  return plan;
}

function applyPlan(plan) {
  const changed = plan.filter((entry) => entry.before !== entry.after);
  const backups = changed.map((entry) => ({ file: entry.file, text: entry.before }));
  const restore = () => {
    for (const backup of backups) {
      try {
        writeFileSync(path.join(root, backup.file), backup.text, 'utf8');
      } catch {
        // The original error is more useful than a rollback failure.
      }
    }
  };
  try {
    for (const entry of changed) {
      try {
        writeFileSync(path.join(root, entry.file), entry.after, 'utf8');
      } catch (error) {
        throw new Error(`${entry.file}: ${error.message}`);
      }
    }
  } catch (error) {
    restore();
    throw error;
  }
  return { changed, restore };
}

function verifyApplied(state, nextVersion) {
  const problems = [];
  for (const definition of state.definitions) {
    try {
      const value = readDefinition(readText(definition.file), definition);
      if (value !== nextVersion) problems.push(`${definition.file}: expected ${nextVersion}, found ${value}`);
    } catch (error) {
      problems.push(error.message);
    }
  }
  for (const document of state.documents) {
    const text = readText(document.file);
    const leftover = countVersionOccurrences(text, state.version);
    if (leftover > 0) problems.push(`${document.file}: still contains ${state.version}`);
    if (document.count > 0) {
      const updated = countVersionOccurrences(text, nextVersion);
      if (updated < document.count) {
        problems.push(`${document.file}: expected ${document.count} references to ${nextVersion}, found ${updated}`);
      }
    }
  }
  return problems;
}

function printSuccess(state, nextVersion, changed) {
  console.log(`Bumped ${state.version} -> ${nextVersion}.`);
  console.log('\nChanged:');
  for (const entry of changed) console.log(`  ${entry.file}`);
  console.log(`\nNext:
  go test ./...
  go vet ./...
  pnpm --dir web check
  pnpm --dir web build
  git diff
  git tag v${nextVersion}`);
}

function ask(question) {
  if (!prompt) prompt = createInterface({ input: process.stdin, output: process.stdout });
  return prompt.question(question).then((answer) => answer.trim());
}

function closePrompt() {
  if (prompt) {
    prompt.close();
    prompt = null;
  }
}

function suggestPatch(current) {
  try {
    const parsed = parseVersion(current);
    if (parsed.prerelease || parsed.build) return '';
    return `${parsed.major}.${parsed.minor}.${parsed.patch + 1}`;
  } catch {
    return '';
  }
}

function nextVersion(value, current) {
  const keyword = String(value).trim().toLowerCase();
  if (keyword === 'patch' || keyword === 'minor' || keyword === 'major') {
    const parsed = parseVersion(current, 'current version');
    if (parsed.prerelease || parsed.build) {
      throw new Error(`current version ${current} has a suffix; enter an explicit version`);
    }
    if (keyword === 'major') return `${parsed.major + 1}.0.0`;
    if (keyword === 'minor') return `${parsed.major}.${parsed.minor + 1}.0`;
    return `${parsed.major}.${parsed.minor}.${parsed.patch + 1}`;
  }
  return parseVersion(value, 'new version').raw;
}

function ensureNewer(next, current) {
  if (compareVersions(parseVersion(next, 'new version'), parseVersion(current, 'current version')) <= 0) {
    throw new Error(`new version ${next} must be greater than current ${current}`);
  }
}

async function chooseVersion(current, options) {
  if (options.set) {
    const next = nextVersion(options.set, current);
    ensureNewer(next, current);
    return next;
  }
  if (!process.stdin.isTTY) {
    throw new Error('no interactive terminal; pass --set <version> and --yes');
  }

  console.log(`Current version: ${current}\n`);
  console.log('Enter patch, minor, major, or an explicit version such as 1.2.3.\n');
  const suggested = suggestPatch(current);
  for (let attempt = 0; attempt < 10; attempt++) {
    const answer = await ask(suggested ? `New version [${suggested}]: ` : 'New version: ');
    if (!answer && suggested) return suggested;
    if (!answer) {
      console.log('Enter a version, for example 1.2.3.');
      continue;
    }
    try {
      const next = nextVersion(answer, current);
      ensureNewer(next, current);
      return next;
    } catch (error) {
      console.log(error.message);
    }
  }
  throw new Error('no version selected');
}

async function confirmWrite() {
  if (!process.stdin.isTTY) {
    throw new Error('no interactive terminal; pass --yes to write the changes');
  }
  return /^(y|yes)$/i.test(await ask('Write these changes? [y/N] '));
}

async function main() {
  const options = parseOptions(process.argv.slice(2));
  if (options.help) {
    usage();
    return;
  }

  const state = loadState();
  const mismatched = state.definitions.some((entry) => entry.version !== state.version);

  if (options.check) {
    printCheck(state);
    if (mismatched) {
      console.error('\nVersion definitions disagree.');
      process.exitCode = 1;
    } else {
      console.log(`\nVersion state is consistent at ${state.version}.`);
    }
    return;
  }

  if (mismatched) {
    printVersionDefinitions(state);
    console.error('\nVersion definitions disagree; fix them before bumping.');
    process.exitCode = 1;
    return;
  }

  const next = await chooseVersion(state.version, options);
  const plan = buildPlan(state, next);
  printPlan(state, next, plan);

  if (options.dryRun) {
    console.log('Dry run: no files written.');
    return;
  }

  if (!options.yes && !(await confirmWrite())) {
    console.log('Cancelled; no files written.');
    return;
  }

  const applied = applyPlan(plan);
  const problems = verifyApplied(state, next);
  if (problems.length > 0) {
    applied.restore();
    console.error('Post-write verification failed; the previous files were restored:');
    for (const problem of problems) console.error(`  ✗ ${problem}`);
    process.exitCode = 1;
    return;
  }
  printSuccess(state, next, applied.changed);
}

process.on('SIGINT', () => {
  closePrompt();
  console.error('\nCancelled.');
  process.exit(130);
});

try {
  await main();
} catch (error) {
  if (error && (error.code === 'ABORT_ERR' || error.name === 'AbortError')) {
    console.error('\nCancelled.');
    process.exitCode = 130;
  } else {
    console.error(`bump-version: ${error.message}`);
    process.exitCode = 1;
  }
} finally {
  closePrompt();
}
