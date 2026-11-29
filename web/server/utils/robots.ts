import { absoluteSiteUrl } from '../../app/utils/siteUrl.ts'

// Crawlers that train models, index for AI answers or fetch pages for a user.
// Named groups make the welcome explicit; a crawler that matches a named
// group ignores `*`, so each group repeats the same private-path rules.
export const AI_CRAWLERS = [
  'GPTBot',
  'OAI-SearchBot',
  'ChatGPT-User',
  'ClaudeBot',
  'Claude-SearchBot',
  'Claude-User',
  'PerplexityBot',
  'Perplexity-User',
  'Google-Extended',
  'Applebot-Extended',
  'Amazonbot',
  'meta-externalagent',
  'MistralAI-User',
  'DuckAssistBot',
  'CCBot',
] as const

export const PRIVATE_PATH_PREFIXES = [
  '/admin',
  '/compte',
  '/api/v1/account',
  '/api/v1/auth',
  '/api/v1/internal',
] as const

// Public URLs kept out of crawling. Filtered statistics views are noindex
// variants of /statistiques, yet each one runs a live history aggregation:
// crawlers walking every film, cinema and city filter made them most of the
// database time. /statistiques itself stays crawlable.
export const CRAWL_EXCLUDED_PREFIXES = ['/statistiques?'] as const

export function renderRobotsTxt(siteUrl: string): string {
  // Disallow lines come first: RFC 9309 crawlers apply the longest match
  // wherever it is, while crawlers following the original convention stop
  // at the first matching line and would otherwise read Allow: / first.
  const rules = [
    ...PRIVATE_PATH_PREFIXES.map((path) => `Disallow: ${path}`),
    ...CRAWL_EXCLUDED_PREFIXES.map((path) => `Disallow: ${path}`),
    'Allow: /',
  ]
  return [
    `# Guide pour agents IA et LLM : ${absoluteSiteUrl(siteUrl, '/llms.txt')}`,
    '',
    'User-agent: *',
    'Content-Signal: search=yes, ai-input=yes, ai-train=yes',
    ...rules,
    '',
    ...AI_CRAWLERS.map((agent) => `User-agent: ${agent}`),
    ...rules,
    '',
    `Sitemap: ${absoluteSiteUrl(siteUrl, '/sitemap.xml')}`,
    '',
  ].join('\n')
}
