import {
  type ApiTextBlock,
  type ApiTextPart,
  apiTextBlocks,
  apiTextParts,
  apiTextSection,
  typographic,
} from './apiText.ts'

/** Path shared by every public route, left out of the reference rows. */
export const PUBLIC_API_PREFIX = '/api/v1'

const TERMS_HEADING = "Conditions d'utilisation"
// The document itself is linked next to the reference.
const DOCUMENT_TAG = 'Méta'
const REFERENCE_TAGS = ['Séances', 'Films', 'Cinémas']

export interface OpenApiSchema {
  $ref?: string
  type?: string | string[]
  description?: string
  oneOf?: OpenApiSchema[]
  format?: string
  enum?: (string | number)[]
  default?: string | number | boolean
  items?: OpenApiSchema
  properties?: Record<string, OpenApiSchema>
}

export interface OpenApiParameter {
  $ref?: string
  name?: string
  required?: boolean
  description?: string
  schema?: OpenApiSchema
}

export interface OpenApiOperation {
  summary: string
  description?: string
  tags: string[]
  parameters?: OpenApiParameter[]
  responses: Record<
    string,
    { content?: Record<string, { schema: OpenApiSchema }> }
  >
}

/** The parts of our own OpenAPI document that the developer page shows. */
export interface OpenApiDocument {
  info: { description: string }
  paths: Record<string, { get?: OpenApiOperation }>
  components: {
    parameters?: Record<string, OpenApiParameter>
    schemas: Record<string, OpenApiSchema>
  }
}

export interface ApiReferenceParameter {
  name: string
  type: string
  required: boolean
  description: ApiTextPart[]
  values: string[]
  defaultValue: string
}

export interface ApiReferenceField {
  name: string
  type: string
  description: ApiTextPart[]
}

export interface ApiReferenceRoute {
  id: string
  path: string
  summary: string
  description: ApiTextBlock[]
  parameters: ApiReferenceParameter[]
  /** Whether the answer is a list of objects holding the fields. */
  list: boolean
  fields: ApiReferenceField[]
}

export interface ApiReference {
  groups: { name: string; routes: ApiReferenceRoute[] }[]
  terms: ApiTextBlock[]
}

function referenceName(reference: string): string {
  return reference.slice(reference.lastIndexOf('/') + 1)
}

function resolveSchema(
  document: OpenApiDocument,
  schema: OpenApiSchema,
): OpenApiSchema {
  if (!schema.$ref) return schema
  const target = document.components.schemas[referenceName(schema.$ref)]
  if (!target) throw new Error(`Unknown API schema ${schema.$ref}`)
  return resolveSchema(document, target)
}

function resolveParameter(
  document: OpenApiDocument,
  parameter: OpenApiParameter,
): OpenApiParameter {
  if (!parameter.$ref) return parameter
  const target = document.components.parameters?.[referenceName(parameter.$ref)]
  if (!target) throw new Error(`Unknown API parameter ${parameter.$ref}`)
  return target
}

const typeNames = new Map([
  ['integer', 'nombre entier'],
  ['number', 'nombre'],
  ['boolean', 'true ou false'],
])

function typeName(schema: OpenApiSchema): string {
  if (schema.enum) return 'choix'
  if (schema.format === 'date') return 'date'
  const type = Array.isArray(schema.type) ? schema.type[0] : schema.type
  return typeNames.get(type ?? '') ?? 'texte'
}

function fieldTypeName(
  document: OpenApiDocument,
  schema: OpenApiSchema,
): string {
  const nullable =
    (Array.isArray(schema.type) && schema.type.includes('null')) ||
    (schema.oneOf?.some(({ type }) => type === 'null') ?? false)
  const value = resolveSchema(
    document,
    schema.oneOf?.find(({ type }) => type !== 'null') ?? schema,
  )
  const type = Array.isArray(value.type) ? value.type[0] : value.type
  let name = typeName(value)
  if (type === 'array') name = 'liste'
  else if (type === 'object') name = 'objet'
  else if (value.format === 'date-time') name = 'date et heure'
  return nullable ? `${name} ou null` : name
}

function referenceParameter(
  document: OpenApiDocument,
  raw: OpenApiParameter,
): ApiReferenceParameter {
  const parameter = resolveParameter(document, raw)
  const schema = resolveSchema(document, parameter.schema ?? {})
  return {
    name: parameter.name ?? '',
    type: typeName(schema),
    required: parameter.required === true,
    description: apiTextParts(parameter.description ?? ''),
    values: (schema.enum ?? []).map(String),
    defaultValue: schema.default === undefined ? '' : String(schema.default),
  }
}

function referenceRoute(
  document: OpenApiDocument,
  path: string,
  operation: OpenApiOperation,
): ApiReferenceRoute {
  const answer = resolveSchema(
    document,
    operation.responses['200']?.content?.['application/json']?.schema ?? {},
  )
  const list = answer.type === 'array'
  const fields = list ? resolveSchema(document, answer.items ?? {}) : answer
  const shortPath = path.startsWith(`${PUBLIC_API_PREFIX}/`)
    ? path.slice(PUBLIC_API_PREFIX.length)
    : path
  return {
    id: `route${shortPath.replace(/[^a-z]+/g, '-').replace(/-$/, '')}`,
    path: shortPath,
    summary: typographic(operation.summary),
    description: apiTextBlocks(operation.description ?? ''),
    parameters: (operation.parameters ?? []).map((parameter) =>
      referenceParameter(document, parameter),
    ),
    list,
    fields: Object.entries(fields.properties ?? {}).map(([name, field]) => ({
      name,
      type: fieldTypeName(document, field),
      description: apiTextParts(field.description ?? ''),
    })),
  }
}

/** What the developer page shows of the API document, and nothing more. */
export function buildApiReference(document: OpenApiDocument): ApiReference {
  const routes = Object.entries(document.paths).flatMap(([path, { get }]) =>
    get && !get.tags.includes(DOCUMENT_TAG)
      ? [{ tag: get.tags[0] ?? '', route: referenceRoute(document, path, get) }]
      : [],
  )
  // A tag added to the document shows after the known ones.
  const tags = [
    ...new Set([...REFERENCE_TAGS, ...routes.map(({ tag }) => tag)]),
  ]
  return {
    groups: tags
      .map((name) => ({
        name,
        routes: routes
          .filter(({ tag }) => tag === name)
          .map(({ route }) => route),
      }))
      .filter((group) => group.routes.length > 0),
    terms: apiTextBlocks(
      apiTextSection(document.info.description, TERMS_HEADING),
    ),
  }
}
