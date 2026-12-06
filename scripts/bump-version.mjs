#!/usr/bin/env node
// Bump the application version in every default a build reads, plus the version
// examples in README.md. Documentation under docs/ is edited by hand.
import { readFile, writeFile } from 'node:fs/promises';
import path from 'node:path';
import process from 'node:process';
import { createInterface } from 'node:readline';
import { fileURLToPath } from 'node:url';

const root = path.resolve(fileURLToPath(new URL('..', import.meta.url)));

// Each rule matches the assignment or tag that carries the version, never a
// fixed line, so reformatting the surrounding file does not break the bump.
// Every pattern has the same three groups: text before the version, the
// version itself, and text after it.
const TARGETS = [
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
  // Download and build examples; only `vX.Y.Z` tag references are touched, so
  // toolchain versions in the same file stay as they are.
  { file: 'README.md', pattern: /(v)(\d+\.\d+\.\d+)()/g },
];

const SEMVER = /^(\d+)\.(\d+)\.(\d+)$/;

const USAGE = `Usage: node scripts/bump-version.mjs [version] [options]

Update the application version in every default a build reads and in the
version examples in README.md. Documentation under docs/ is not modified.

Arguments:
  version            explicit version (x.y.z, a leading "v" is allowed);
                     without it, ask for patch, minor, major, or x.y.z

Options:
  -y, --yes          skip the confirmation prompt
  -n, --dry-run      print the planned changes without writing
  -h, --help         show this help
`;

function fail(message) {
  console.error(`error: ${message}`);
  process.exit(1);
}

function parseArgs(argv) {
  const options = { version: '', yes: false, dryRun: false };
  for (const arg of argv) {
    if (arg === '-y' || arg === '--yes') {
      options.yes = true;
    } else if (arg === '-n' || arg === '--dry-run') {
      options.dryRun = true;
    } else if (arg === '-h' || arg === '--help') {
      console.log(USAGE);
      process.exit(0);
    } else if (arg.startsWith('-')) {
      fail(`unknown option: ${arg}\n\n${USAGE}`);
    } else if (options.version) {
      fail(`only one version argument is allowed\n\n${USAGE}`);
    } else {
      options.version = arg;
    }
  }
  return options;
}

function findVersions(text, file, pattern) {
  const matches = [...text.matchAll(pattern)];
  if (matches.length === 0) {
    throw new Error(`${file}: version field not found`);
  }
  return matches;
}

async function readVersionEntries() {
  const entries = [];
  for (const target of TARGETS) {
    const text = await readFile(path.join(root, target.file), 'utf8');
    for (const match of findVersions(text, target.file, target.pattern)) {
      entries.push({ file: target.file, version: match[2] });
    }
  }
  return entries;
}

async function readCurrentVersion() {
  const entries = await readVersionEntries();
  const versions = new Set(entries.map((entry) => entry.version));
  if (versions.size !== 1) {
    const byFile = new Map();
    for (const entry of entries) {
      if (!byFile.has(entry.file)) {
        byFile.set(entry.file, new Set());
      }
      byFile.get(entry.file).add(entry.version);
    }
    const detail = [...byFile].map(([file, found]) => `  ${file}: ${[...found].join(', ')}`).join('\n');
    throw new Error(`version fields disagree:\n${detail}`);
  }
  return { version: [...versions][0], files: TARGETS.map((target) => target.file) };
}

function nextVersion(input, current) {
  const keyword = input.trim().toLowerCase();
  const match = SEMVER.exec(current);
  if (keyword === 'patch' || keyword === 'minor' || keyword === 'major') {
    if (!match) {
      throw new Error(`current version is not x.y.z: ${current}`);
    }
    const [major, minor, patch] = [Number(match[1]), Number(match[2]), Number(match[3])];
    if (keyword === 'major') return `${major + 1}.0.0`;
    if (keyword === 'minor') return `${major}.${minor + 1}.0`;
    return `${major}.${minor}.${patch + 1}`;
  }

  const value = input.trim().replace(/^[vV]/, '');
  if (!SEMVER.test(value)) return '';
  if (value === current) return '';
  return value;
}

function suggestPatch(current) {
  const match = SEMVER.exec(current);
  if (!match) return '';
  return `${match[1]}.${match[2]}.${Number(match[3]) + 1}`;
}

// One interface for every question keeps buffered answers intact when stdin is
// piped, and still lets a terminal echo and edit the answer.
function openPrompt() {
  const readline = createInterface({
    input: process.stdin,
    output: process.stdout,
    terminal: process.stdin.isTTY,
  });
  const lines = readline[Symbol.asyncIterator]();
  return {
    async ask(text) {
      process.stdout.write(text);
      const { value, done } = await lines.next();
      if (done) {
        const error = new Error('input closed');
        error.name = 'AbortError';
        throw error;
      }
      if (!process.stdin.isTTY) {
        process.stdout.write(`${value}\n`);
      }
      return value;
    },
    close() {
      readline.close();
    },
  };
}

async function askVersion(prompt, current) {
  const suggested = suggestPatch(current);
  for (;;) {
    const label = suggested ? ` [${suggested}]` : '';
    const answer = await prompt.ask(`New version (patch, minor, major, or x.y.z)${label}: `);
    if (!answer.trim() && suggested) {
      return suggested;
    }
    const next = nextVersion(answer, current);
    if (next) {
      return next;
    }
    console.log(`"${answer.trim()}" is not a new version; enter patch, minor, major, or a different x.y.z.`);
  }
}

async function askConfirmation(prompt, version, files) {
  console.log(`\nUpdate ${files.length} files to ${version}:`);
  for (const file of files) {
    console.log(`  ${file}`);
  }
  const answer = await prompt.ask('Proceed? [y/N] ');
  return /^y(es)?$/i.test(answer.trim());
}

async function writeVersion(version) {
  for (const target of TARGETS) {
    const targetPath = path.join(root, target.file);
    const text = await readFile(targetPath, 'utf8');
    target.pattern.lastIndex = 0;
    const updated = text.replace(
      target.pattern,
      (_match, before, _current, after = '') => `${before}${version}${after}`,
    );
    if (updated !== text) {
      await writeFile(targetPath, updated, 'utf8');
    }
  }
}

async function verifyVersion(version) {
  for (const entry of await readVersionEntries()) {
    if (entry.version !== version) {
      throw new Error(`${entry.file}: expected ${version}, found ${entry.version}`);
    }
  }
}

async function main() {
  const options = parseArgs(process.argv.slice(2));

  let current;
  try {
    current = await readCurrentVersion();
  } catch (error) {
    fail(error.message);
  }

  console.log(`Current version: ${current.version}`);

  const interactive = !options.version || (!options.yes && !options.dryRun);
  const prompt = interactive ? openPrompt() : null;
  let version;
  try {
    if (options.version) {
      version = nextVersion(options.version, current.version);
      if (!version) {
        fail(`"${options.version}" is not a new version; use x.y.z or patch, minor, major`);
      }
    } else {
      version = await askVersion(prompt, current.version);
    }

    if (!options.yes && !options.dryRun) {
      const confirmed = await askConfirmation(prompt, version, current.files);
      if (!confirmed) {
        console.log('Nothing changed.');
        return;
      }
    }
  } catch (error) {
    if (error.name === 'AbortError') {
      console.log('\nAborted.');
      process.exit(130);
    }
    throw error;
  } finally {
    prompt?.close();
  }

  if (options.dryRun) {
    console.log(`\nWould update ${current.files.length} files from ${current.version} to ${version}:`);
    for (const file of current.files) {
      console.log(`  ${file}`);
    }
    console.log('No files were written.');
    return;
  }

  await writeVersion(version);
  await verifyVersion(version);
  console.log(`\nBumped ${current.version} -> ${version} in ${current.files.length} files.`);
  console.log(`Review the diff, run the checks, then tag v${version} for a release build.`);
}

main().catch((error) => {
  fail(error.message);
});
