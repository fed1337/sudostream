#!/usr/bin/env node

import { readdirSync, readFileSync, statSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const srcRoot = join(dirname(fileURLToPath(import.meta.url)), "..", "src");
const localeFiles = {
  en: join(srcRoot, "locales/en/translation.json"),
  ru: join(srcRoot, "locales/ru/translation.json"),
};

const SOURCE_EXT = new Set([".ts", ".tsx", ".js", ".jsx"]);
const SKIP_DIRS = new Set(["client", "locales", "node_modules"]);
const KEY_PATTERN = /^[A-Za-z][A-Za-z0-9_-]*(\.[A-Za-z0-9_-]+)+$/;

function flattenKeys(value, prefix = "") {
  if (value === null || typeof value !== "object" || Array.isArray(value)) {
    return prefix ? [prefix] : [];
  }

  const keys = [];
  for (const [name, child] of Object.entries(value)) {
    const path = prefix ? `${prefix}.${name}` : name;
    if (child !== null && typeof child === "object" && !Array.isArray(child)) {
      keys.push(...flattenKeys(child, path));
    } else {
      keys.push(path);
    }
  }
  return keys;
}

function walkSourceFiles(dir, files = []) {
  for (const name of readdirSync(dir)) {
    const path = join(dir, name);
    const stat = statSync(path);
    if (stat.isDirectory()) {
      if (!SKIP_DIRS.has(name)) {
        walkSourceFiles(path, files);
      }
      continue;
    }
    const ext = name.slice(name.lastIndexOf("."));
    if (SOURCE_EXT.has(ext)) {
      files.push(path);
    }
  }
  return files;
}

function collectQuotedStrings(source, into) {
  const patterns = [/"((?:\\.|[^"\\])*)"/g, /'((?:\\.|[^'\\])*)'/g, /`([^`$]*)`/g];
  for (const pattern of patterns) {
    for (const match of source.matchAll(pattern)) {
      into.add(match[1]);
    }
  }
}

function collectTemplatePrefixes(source, into) {
  for (const match of source.matchAll(/`([^`$]*)\$\{/g)) {
    const prefix = match[1];
    if (prefix.includes(".")) {
      into.add(prefix);
    }
  }
}

function collectI18nReferences(source, into) {
  const patterns = [
    /\bt\(\s*["']([^"']+)["']/g,
    /\bt\(\s*`([^`$]+)`/g,
    /(?:labelKey|fallbackKey|titleKey):\s*["']([^"']+)["']/g,
  ];
  for (const pattern of patterns) {
    for (const match of source.matchAll(pattern)) {
      if (KEY_PATTERN.test(match[1])) {
        into.add(match[1]);
      }
    }
  }
}

function flipFirstLetter(value) {
  const first = value[0];
  return first === first.toUpperCase()
    ? first.toLowerCase() + value.slice(1)
    : first.toUpperCase() + value.slice(1);
}

function remainderUsed(remainder, quoted) {
  if (!remainder) {
    return false;
  }
  if (quoted.has(remainder) || /^\d+$/.test(remainder)) {
    return true;
  }
  return quoted.has(flipFirstLetter(remainder));
}

function keyUsed(key, quoted, prefixes) {
  if (quoted.has(key)) {
    return true;
  }
  for (const prefix of prefixes) {
    if (key.startsWith(prefix) && remainderUsed(key.slice(prefix.length), quoted)) {
      return true;
    }
  }
  return false;
}

function loadLocale(path) {
  return new Set(flattenKeys(JSON.parse(readFileSync(path, "utf8"))));
}

function report(title, items) {
  if (items.length === 0) {
    return false;
  }
  console.error(`${title} (${items.length}):`);
  for (const item of items) {
    console.error(`  ${item}`);
  }
  return true;
}

const locales = Object.fromEntries(
  Object.entries(localeFiles).map(([code, path]) => [code, loadLocale(path)]),
);
const allKeys = new Set([...locales.en, ...locales.ru]);

const quoted = new Set();
const prefixes = new Set();
const referenced = new Set();
const sourceFiles = walkSourceFiles(srcRoot);
for (const file of sourceFiles) {
  const source = readFileSync(file, "utf8");
  collectQuotedStrings(source, quoted);
  collectTemplatePrefixes(source, prefixes);
  collectI18nReferences(source, referenced);
}

const unused = [...allKeys]
  .filter((key) => !keyUsed(key, quoted, prefixes))
  .sort((a, b) => a.localeCompare(b));
const missingInRu = [...locales.en]
  .filter((key) => !locales.ru.has(key))
  .sort((a, b) => a.localeCompare(b));
const missingInEn = [...locales.ru]
  .filter((key) => !locales.en.has(key))
  .sort((a, b) => a.localeCompare(b));
const referencedMissing = [...referenced]
  .filter((key) => !allKeys.has(key))
  .sort((a, b) => a.localeCompare(b));

const failed =
  report("Unused i18n keys", unused) |
  report("Keys missing from ru", missingInRu) |
  report("Keys missing from en", missingInEn) |
  report("Referenced keys missing from locale files", referencedMissing);

if (!failed) {
  console.log(
    `i18n audit: ${allKeys.size} keys, ${sourceFiles.length} source files, no unused or mismatched keys.`,
  );
  process.exit(0);
}

console.error(`i18n audit scanned ${sourceFiles.length} files, ${allKeys.size} keys.`);
process.exit(1);
