import openapiTS, { astToString } from 'openapi-typescript'
import ts from 'typescript'
import { readFile, writeFile } from 'node:fs/promises'
import { execFileSync } from 'node:child_process'
const root = new URL('../', import.meta.url)
const schema = execFileSync('go', ['run', './cmd/jobs', 'schema'], { cwd: root })
const types = await openapiTS(schema.toString(), {
  arrayLength: false,
  defaultNonNullable: false,
  transform(value) {
    if (value.format === 'binary') return ts.factory.createTypeReferenceNode('Blob')
    return undefined
  },
})
// Generate a compact, data-only runtime contract without browser code generation.
const obj = (input: unknown): input is Record<string, unknown> =>
  !!input && typeof input === 'object' && !Array.isArray(input)
const api: unknown = JSON.parse(schema.toString())
if (!obj(api) || !obj(api['components']) || !obj(api['components']['schemas']))
  throw Error('Missing component schemas')
const schemas = api['components']['schemas']
const definitions: Record<string, unknown> = {}
const allowed = new Set([
  'type',
  'enum',
  'pattern',
  'format',
  'description',
  'items',
  'minItems',
  'maxItems',
  'minLength',
  'maxLength',
  'minimum',
  'maximum',
  'properties',
  'required',
  'additionalProperties',
  '$ref',
])
function collect(name: string) {
  if (Object.hasOwn(definitions, name)) return
  const item = schemas[name]
  if (!obj(item)) throw Error('Missing schema ' + name)
  definitions[name] = item
  walk(item)
}
function walk(item: Record<string, unknown>) {
  for (const prop of Object.keys(item))
    if (!allowed.has(prop)) throw Error('Add runtime validation for schema keyword ' + prop)
  const ref = item['$ref']
  if (typeof ref === 'string') collect(ref.replace('#/components/schemas/', ''))
  const props = item['properties']
  if (obj(props)) for (const value of Object.values(props)) if (obj(value)) walk(value)
  for (const key of ['items', 'additionalProperties']) {
    const value = item[key]
    if (obj(value)) walk(value)
  }
}
// Follow the JSON responses published by Go. Adding a reader to the API
// cannot silently omit its runtime validator or its nested response types.
if (!obj(api['paths'])) throw Error('Missing API paths')
const responses = new Set<string>()
for (const path of Object.values(api['paths'])) {
  if (!obj(path)) continue
  for (const op of Object.values(path)) {
    if (!obj(op) || !obj(op['responses'])) continue
    for (const reply of Object.values(op['responses'])) {
      if (!obj(reply) || !obj(reply['content'])) continue
      const json = reply['content']['application/json']
      if (json === undefined) continue
      const shape = obj(json) ? json['schema'] : undefined
      const ref = obj(shape) ? shape['$ref'] : undefined
      if (typeof ref !== 'string' || !ref.startsWith('#/components/schemas/'))
        throw Error('JSON responses must reference a Go schema')
      responses.add(ref.slice('#/components/schemas/'.length))
    }
  }
}
for (const name of Array.from(responses).sort()) collect(name)
collect('Selection')
collect('DirectoryQuery')
const guards =
  '// Generated from Go by npm run generate.\nexport const boundarySchemas = ' +
  JSON.stringify(definitions, null, 2) +
  ' as const' +
  '\nexport type ResponseName = ' +
  Array.from(responses)
    .sort()
    .map((name) => JSON.stringify(name))
    .join(' | ') +
  '\n'
const outputs = {
  'src/boundaries.generated.ts': guards,
  'api/openapi.json': schema.toString('utf8'),
  'src/openapi.d.ts': astToString(types),
}
for (const [name, content] of Object.entries(outputs)) {
  const url = new URL(name, root)
  if (process.argv.includes('--check')) {
    if ((await readFile(url, 'utf8')) !== content) throw new Error(name + ' is stale. Run npm run generate.')
  } else await writeFile(url, content)
}
