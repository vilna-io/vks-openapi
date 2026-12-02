// Stamp the one HTTP contract version into both committed surface bundles.
// Source specs keep an editor-time development version; contract/VERSION is
// the release authority.
import { readFileSync, writeFileSync } from "node:fs";

const INFO_VERSION = /^  version: .*$/m;

const die = (msg) => {
  console.error(`version: ${msg}`);
  process.exit(1);
};

const parseVersion = (value, source) => {
  if (!/^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$/.test(value)) {
    die(`${source} is not a bare MAJOR.MINOR.PATCH version: ${JSON.stringify(value)}`);
  }
};

const version = (file) => {
  const value = readFileSync(file, "utf8").trim();
  parseVersion(value, file);
  return value;
};

const [mode, versionFile, ...targets] = process.argv.slice(2);

switch (mode) {
  case "stamp": {
    const v = version(versionFile);
    for (const f of targets) {
      const text = readFileSync(f, "utf8");
      if (!INFO_VERSION.test(text)) die(`${f} carries no info.version to stamp`);
      writeFileSync(f, text.replace(INFO_VERSION, `  version: ${v}`));
    }
    break;
  }
  default:
    die("usage: version.mjs stamp <contract VERSION file> <bundle>...");
}
