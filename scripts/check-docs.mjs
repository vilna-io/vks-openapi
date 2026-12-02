import { readFileSync, existsSync } from 'node:fs';
import { dirname, resolve } from 'node:path';

for (const file of ['README.md', 'signer/README.md', 'signer/CHANGELOG.md']) {
  const text = readFileSync(file, 'utf8');
  if (!text.trim()) throw new Error(`${file}: empty document`);
  if (/[\t ]+$/m.test(text)) throw new Error(`${file}: trailing whitespace`);
  for (const [, target] of text.matchAll(/\[[^\]]*\]\(([^)]+)\)/g)) {
    if (/^(?:[a-z]+:|#)/i.test(target)) continue;
    const path = target.split('#')[0];
    if (!existsSync(resolve(dirname(file), path))) {
      throw new Error(`${file}: broken local link ${target}`);
    }
  }
}
