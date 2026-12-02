// Assertions operate on MediaType.schema. Redocly supplies reference
// resolution and locations; each invocation owns its graph traversal state.
const isSchema = value => value !== null && typeof value === 'object' && !Array.isArray(value);

function childSchemas(schema) {
  const children = [];
  for (const key of ['items', 'additionalProperties', 'not', 'if', 'then', 'else']) {
    if (isSchema(schema[key])) children.push([[key], schema[key]]);
  }
  for (const key of ['oneOf', 'anyOf', 'allOf', 'prefixItems']) {
    if (Array.isArray(schema[key])) schema[key].forEach((child, i) => children.push([[key, i], child]));
  }
  for (const key of ['properties', 'patternProperties']) {
    if (isSchema(schema[key])) {
      for (const [name, child] of Object.entries(schema[key])) children.push([[key, name], child]);
    }
  }
  return children;
}

function objectProblems(ctx, check) {
  const seen = new Set();
  const problems = [];
  const step = (schema, location) => {
    if (!isSchema(schema) || seen.has(schema)) return;
    seen.add(schema);
    if ('$ref' in schema) {
      const resolved = ctx.resolve(schema, location.source.absoluteRef);
      if (!resolved || resolved.node === undefined) {
        problems.push({ message: `Cannot resolve schema reference ${schema.$ref}.`, location: location.child('$ref') });
      } else {
        step(resolved.node, resolved.location);
        // Redocly resolves to the terminal target; intermediate reference
        // siblings retain their own source locations in the resolution chain.
        for (const entry of resolved.chain || []) step(entry.node, entry.location);
      }
    }
    // Inspect reference siblings as schema positions too. Their locations
    // belong to the referring document, not the resolved target.
    const types = [].concat(schema.type || []);
    if (types.includes('object') || ['properties', 'patternProperties', 'additionalProperties'].some(key => key in schema)) {
      const problem = check(schema, location);
      if (problem) problems.push(problem);
    }
    for (const [keys, child] of childSchemas(schema)) step(child, location.child(keys));
  };
  step(ctx.rawValue, ctx.baseLocation);
  return problems;
}

function RequestObjectsClosed(_value, _options, ctx) {
  return objectProblems(ctx, (schema, location) => {
    if (schema.additionalProperties !== false && !isSchema(schema.additionalProperties)) {
      return {
        message: 'An object reachable from a request body declares additionalProperties: false to close it, or a schema when it is a map.',
        location,
      };
    }
  });
}

function ResponseObjectsOpen(_value, _options, ctx) {
  return objectProblems(ctx, (schema, location) => {
    if (schema.additionalProperties === false) {
      return {
        message: 'An object reachable from a response is not closed; a client built from it would refuse the next field the service adds.',
        location: location.child('additionalProperties'),
      };
    }
  });
}

export default function vksPlugin() {
  return {
    id: 'vks',
    assertions: {
      requestObjectsClosed: RequestObjectsClosed,
      responseObjectsOpen: ResponseObjectsOpen,
    },
  };
}
