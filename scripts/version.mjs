#!/usr/bin/env node

import { readFile, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const projectRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const versionFile = path.join(projectRoot, 'VERSION');
const packageFile = path.join(projectRoot, 'frontend', 'package.json');
const lockFile = path.join(projectRoot, 'frontend', 'package-lock.json');

const numericIdentifier = '(?:0|[1-9][0-9]*)';
const nonNumericIdentifier = '(?:[0-9]*[A-Za-z-][0-9A-Za-z-]*)';
const prereleaseIdentifier = `(?:${numericIdentifier}|${nonNumericIdentifier})`;
const semverPattern = new RegExp(
  `^(0|[1-9][0-9]*)\\.(0|[1-9][0-9]*)\\.(0|[1-9][0-9]*)` +
  `(?:-(${prereleaseIdentifier}(?:\\.${prereleaseIdentifier})*))?` +
  `(?:\\+([0-9A-Za-z-]+(?:\\.[0-9A-Za-z-]+)*))?$`,
);

async function loadVersionFiles() {
  const version = (await readFile(versionFile, 'utf8')).trim();
  const packageJson = JSON.parse(await readFile(packageFile, 'utf8'));
  const packageLock = JSON.parse(await readFile(lockFile, 'utf8'));
  return { version, packageJson, packageLock };
}

function assertValidAndConsistent({ version, packageJson, packageLock }) {
  if (!semverPattern.test(version)) {
    throw new Error(`VERSION must contain a valid SemVer version; got "${version}".`);
  }

  const mirrors = [
    ['frontend/package.json', packageJson.version],
    ['frontend/package-lock.json', packageLock.version],
    ['frontend/package-lock.json packages[""]', packageLock.packages?.['']?.version],
  ];
  const mismatches = mirrors.filter(([, mirrorVersion]) => mirrorVersion !== version);
  if (mismatches.length > 0) {
    const details = mismatches.map(([file, mirrorVersion]) => `${file}=${mirrorVersion ?? '<missing>'}`).join(', ');
    throw new Error(`VERSION=${version} does not match ${details}. Run node scripts/version.mjs bump <major|minor|patch>.`);
  }
}

async function checkVersion(tag) {
  const metadata = await loadVersionFiles();
  assertValidAndConsistent(metadata);
  if (tag && tag !== `v${metadata.version}`) {
    throw new Error(`Tag "${tag}" must match VERSION as "v${metadata.version}".`);
  }
  console.log(tag
    ? `SemVer ${metadata.version} is consistent with tag ${tag}.`
    : `SemVer ${metadata.version} is consistent across project metadata.`);
}

async function bumpVersion(part, dryRun) {
  if (!['major', 'minor', 'patch'].includes(part)) {
    throw new Error('Usage: node scripts/version.mjs bump <major|minor|patch> [--dry-run].');
  }

  const metadata = await loadVersionFiles();
  assertValidAndConsistent(metadata);
  const stableVersion = metadata.version.match(/^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$/);
  if (!stableVersion) {
    throw new Error('Automatic major/minor/patch bumps require a stable X.Y.Z version without prerelease or build metadata.');
  }

  let major = BigInt(stableVersion[1]);
  let minor = BigInt(stableVersion[2]);
  let patch = BigInt(stableVersion[3]);
  if (part === 'major') {
    major += 1n;
    minor = 0n;
    patch = 0n;
  } else if (part === 'minor') {
    minor += 1n;
    patch = 0n;
  } else {
    patch += 1n;
  }
  const nextVersion = `${major}.${minor}.${patch}`;

  if (dryRun) {
    console.log(`Would bump ${metadata.version} -> ${nextVersion}.`);
    return;
  }

  metadata.packageJson.version = nextVersion;
  metadata.packageLock.version = nextVersion;
  metadata.packageLock.packages[''].version = nextVersion;
  await writeFile(versionFile, `${nextVersion}\n`);
  await writeFile(packageFile, `${JSON.stringify(metadata.packageJson, null, 2)}\n`);
  await writeFile(lockFile, `${JSON.stringify(metadata.packageLock, null, 2)}\n`);
  console.log(`Bumped ${metadata.version} -> ${nextVersion} in VERSION and frontend package metadata. No Git tag was created.`);
}

async function main() {
  const [command, argument, option, extra] = process.argv.slice(2);
  if (command === 'check') {
    if (option || extra) throw new Error('Usage: node scripts/version.mjs check [vX.Y.Z].');
    await checkVersion(argument);
    return;
  }
  if (command === 'bump') {
    if ((option && option !== '--dry-run') || extra) {
      throw new Error('Usage: node scripts/version.mjs bump <major|minor|patch> [--dry-run].');
    }
    await bumpVersion(argument, option === '--dry-run');
    return;
  }
  throw new Error('Usage: node scripts/version.mjs <check [vX.Y.Z] | bump <major|minor|patch> [--dry-run]>.');
}

main().catch((error) => {
  console.error(`Versioning error: ${error.message}`);
  process.exitCode = 1;
});
