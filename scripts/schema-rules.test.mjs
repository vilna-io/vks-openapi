import assert from 'node:assert/strict';
import test from 'node:test';
import vksPlugin from '../plugins/vks-plugin.mjs';

const entry = 'https://schemas.test/api/root.yaml';
function location(url, pointer = '') {
  return {
    source: { absoluteRef: url }, pointer,
    child(keys) {
      return location(url, `${pointer}/${[].concat(keys).map(k => String(k).replaceAll('~', '~0').replaceAll('/', '~1')).join('/')}`);
    },
  };
}
function run(direction, schema, documents = {}) {
  return vksPlugin().assertions[direction](schema, {}, {
    rawValue: schema, baseLocation: location(entry),
    resolve(ref, base) {
      const target = new URL(ref.$ref, base);
      const node = documents[target.href];
      return node === undefined ? undefined : { node, location: location(target.origin + target.pathname, target.hash.slice(1)) };
    },
  });
}
const request = (schema, docs) => run('requestObjectsClosed', schema, docs);
const response = (schema, docs) => run('responseObjectsOpen', schema, docs);
const closed = () => ({ type: 'object', additionalProperties: false });

test('requests require false or a map schema; responses permit omitted/true/schema', () => {
  for (const additionalProperties of [undefined, true, null, [], 'false']) {
    assert.equal(request({ type: 'object', additionalProperties }).length, 1);
  }
  assert.equal(request(closed()).length, 0);
  for (const schema of [{ type: 'object' }, { additionalProperties: true }, { additionalProperties: { type: 'string' } }]) {
    assert.equal(response(schema).length, 0);
  }
  assert.equal(request({ additionalProperties: { type: 'string' } }).length, 0);
});
test('walks schema slots including nested arrays, compositions and map values', () => {
  for (const wrap of [
    child => ({ properties: { 'a/b~c': child } }),
    child => ({ patternProperties: { '.*': child } }),
    child => ({ items: { items: child } }),
    child => ({ additionalProperties: child }),
    ...['oneOf', 'anyOf', 'allOf', 'prefixItems'].map(key => child => ({ [key]: [child] })),
    ...['not', 'if', 'then', 'else'].map(key => child => ({ [key]: child })),
  ]) {
    assert.equal(response(wrap(closed())).length, 1);
    const requestSchema = wrap({ type: ['object', 'null'] });
    if (requestSchema.properties || requestSchema.patternProperties) requestSchema.additionalProperties = false;
    const problems = request(requestSchema);
    assert.equal(problems.length, 1);
    assert.notEqual(problems[0].location.pointer, '');
  }
  assert.equal(response({ type: ['object', 'null'], additionalProperties: false }).length, 1);
});
test('follows relative ref chains and cycles using each owning document', () => {
  const a = { $ref: '../values/b.yaml#/record' };
  const b = closed();
  b.properties = { self: { $ref: '../models/a.yaml' } };
  const docs = { 'https://schemas.test/api/models/a.yaml': a, 'https://schemas.test/api/values/b.yaml#/record': b };
  const schema = { $ref: './models/a.yaml' };
  assert.equal(request(schema, docs).length, 0);
  const problems = response(schema, docs);
  assert.equal(problems.length, 1);
  assert.equal(problems[0].location.source.absoluteRef, 'https://schemas.test/api/values/b.yaml');
  assert.equal(problems[0].location.pointer, '/record/additionalProperties');
});
test('visits are independent across directions and calls', () => {
  const schema = closed();
  assert.equal(request(schema).length, 0);
  assert.equal(response(schema).length, 1);
  assert.equal(response(schema).length, 1);
});
test('unresolved references are explicit diagnostics', () => {
  for (const direction of ['requestObjectsClosed', 'responseObjectsOpen']) {
    const problems = run(direction, { $ref: 'missing.yaml' });
    assert.equal(problems.length, 1);
    assert.match(problems[0].message, /resolve.*missing.yaml/i);
    assert.equal(problems[0].location.pointer, '/$ref');
  }
});
test('ref siblings are visited, while examples and defaults are ignored', () => {
  const schema = { $ref: 'base.yaml', properties: { nested: closed() }, example: closed(), default: closed(), examples: [closed()] };
  const problems = response(schema, { 'https://schemas.test/api/base.yaml': { type: 'string' } });
  assert.equal(problems.length, 1);
  assert.equal(problems[0].location.pointer, '/properties/nested/additionalProperties');
  assert.equal(response({ type: 'string', example: closed(), default: closed() }).length, 0);
});

test('typed maps validate their values and properties-only records need closure', () => {
  assert.equal(request({ additionalProperties: {} }).length, 0);
  assert.equal(request({ properties: {} }).length, 1);
  assert.equal(request({ patternProperties: {} }).length, 1);
  assert.equal(request({ additionalProperties: { type: 'object' } }).length, 1);
  assert.equal(response({ additionalProperties: { type: 'object' } }).length, 0);
  const problems = response({ additionalProperties: { properties: { value: closed() } } });
  assert.equal(problems.length, 1);
  assert.equal(problems[0].location.pointer, '/additionalProperties/properties/value/additionalProperties');
});
test('shared schema nodes are checked once; JSON pointer locations escape property names', () => {
  const shared = closed();
  const problems = response({ properties: { 'a/b~c': shared, second: shared }, oneOf: [false, true] });
  assert.equal(problems.length, 1);
  assert.equal(problems[0].location.pointer, '/properties/a~1b~0c/additionalProperties');
});


test('Redocly terminal resolution preserves intermediate siblings and their relative refs', () => {
  for (const direction of ['requestObjectsClosed', 'responseObjectsOpen']) {
    const root = { $ref: './models/intermediate.yaml' };
    const intermediate = {
      $ref: '../terminal.yaml', additionalProperties: false,
      properties: { nested: { $ref: '../values/nested.yaml' } },
    };
    // The intermediate record is closed for requests and open for responses,
    // so the only violation must come from its nested relative reference.
    if (direction === 'responseObjectsOpen') delete intermediate.additionalProperties;
    const nested = direction === 'requestObjectsClosed' ? { type: 'object' } : closed();
    const terminal = { type: 'string' };
    const intermediateLocation = location('https://schemas.test/api/models/intermediate.yaml');
    const problems = vksPlugin().assertions[direction](root, {}, {
      rawValue: root, baseLocation: location(entry),
      resolve(ref, base) {
        const target = new URL(ref.$ref, base).href;
        if (target === 'https://schemas.test/api/values/nested.yaml') {
          return { node: nested, location: location(target) };
        }
        assert.ok(['https://schemas.test/api/models/intermediate.yaml', 'https://schemas.test/api/terminal.yaml'].includes(target));
        return {
          node: terminal, location: location('https://schemas.test/api/terminal.yaml'),
          chain: [{ node: intermediate, document: { source: intermediateLocation.source, parsed: intermediate }, location: intermediateLocation }],
        };
      },
    });
    assert.equal(problems.length, 1);
    assert.equal(problems[0].location.source.absoluteRef, 'https://schemas.test/api/values/nested.yaml');
    assert.equal(problems[0].location.pointer, direction === 'requestObjectsClosed' ? '' : '/additionalProperties');
  }
});
