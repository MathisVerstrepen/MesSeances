/** A run of text from the API description, code when it was between backticks. */
export interface ApiTextPart {
  text: string
  code: boolean
}

export type ApiTextBlock =
  | { kind: 'paragraph'; parts: ApiTextPart[] }
  | { kind: 'list'; items: ApiTextPart[][] }

/** The description is typed with straight apostrophes, the site is not. */
export function typographic(text: string): string {
  return text.replaceAll("'", '’')
}

export function apiTextParts(text: string): ApiTextPart[] {
  return text
    .replace(/\s+/g, ' ')
    .trim()
    .split('`')
    .map((part, index) =>
      index % 2 === 1
        ? { text: part, code: true }
        : { text: typographic(part), code: false },
    )
    .filter((part) => part.text !== '')
}

/**
 * Reads the little Markdown the API description uses: paragraphs, « - » lists
 * and code between backticks. Anything else stays plain text.
 */
export function apiTextBlocks(markdown: string): ApiTextBlock[] {
  return markdown
    .split(/\n\s*\n/)
    .map((block) => block.trim())
    .filter((block) => block !== '')
    .map((block) =>
      block.startsWith('- ')
        ? {
            kind: 'list',
            items: block.slice(2).split(/\n- /).map(apiTextParts),
          }
        : { kind: 'paragraph', parts: apiTextParts(block) },
    )
}

/** The part of a Markdown document under one « ## » heading; '' if missing. */
export function apiTextSection(markdown: string, heading: string): string {
  const section = markdown
    .split(/^## /m)
    .find((part) => part.split('\n', 1)[0]!.trim() === heading)
  return section ? section.slice(section.indexOf('\n') + 1).trim() : ''
}
