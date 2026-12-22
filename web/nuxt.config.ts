import tailwindcss from '@tailwindcss/vite'
import {
  accountPageRoots,
  accountPrivacyHeaders,
} from './shared/accountPrivacy'
import {
  PUBLIC_PAGE_CACHE_SECONDS,
  publicPageCacheRoutes,
} from './shared/publicPageCache'

declare const process: { env: Record<string, string | undefined> }

export default defineNuxtConfig({
  compatibilityDate: '2024-11-01',
  devtools: { enabled: false },
  experimental: {
    checkOutdatedBuildInterval: false,
    emitRouteChunkError: 'manual',
    // Cached pages carry their own data: a separate payload made browsers and
    // crawlers render each page twice. Client navigation still fetches it.
    payloadExtraction: 'client',
    defaults: {
      nuxtLink: {
        prefetchOn: {
          visibility: false,
          interaction: true,
        },
      },
    },
  },
  modules: ['@vite-pwa/nuxt'],
  routeRules: {
    '/guides': { redirect: { to: '/articles', statusCode: 301 } },
    '/guides/imax': { redirect: { to: '/articles/imax', statusCode: 301 } },
    '/sitemaps/guides.xml': {
      redirect: { to: '/sitemaps/articles.xml', statusCode: 301 },
    },
    ...Object.fromEntries(
      [...accountPageRoots, '/api/v1/auth', '/api/v1/account'].flatMap((path) =>
        [path, `${path}/**`].map((pattern) => [
          pattern,
          {
            cache: false,
            prerender: false,
            headers: accountPrivacyHeaders,
          },
        ]),
      ),
    ),
    '/_nuxt/builds/latest.json': {
      cache: false,
      headers: { 'Cache-Control': 'no-store' },
    },
  },
  // Server-rendered public pages are reused for a few minutes so crawlers do
  // not turn every visit into API calls. Account state renders client-side
  // only, and routes with cookies or private data stay out of this list.
  $production: {
    routeRules: Object.fromEntries(
      publicPageCacheRoutes.map((pattern) => [
        pattern,
        { cache: { maxAge: PUBLIC_PAGE_CACHE_SECONDS, swr: false } },
      ]),
    ),
  },
  hooks: {
    'pwa:beforeBuildServiceWorker'(options) {
      // Nuxt's preceding transform adds this mutable pointer back to precache.
      options.workbox.manifestTransforms = [
        ...(options.workbox.manifestTransforms || []),
        (entries) => ({
          manifest: entries.filter(
            (entry) =>
              !entry.url.split('?')[0]?.endsWith('/builds/latest.json'),
          ),
          warnings: [],
        }),
      ]
    },
  },
  nitro: {
    devProxy: {
      '/api': { target: 'http://localhost:8080/api', changeOrigin: false },
    },
    // Build brotli and gzip copies of public assets; Nitro serves the one the
    // browser accepts. The reverse proxy only compresses dynamic responses.
    compressPublicAssets: { gzip: true, brotli: true },
  },
  build: {
    transpile: ['@vuepic/vue-datepicker'],
  },
  css: ['~/assets/css/main.css'],
  vite: {
    plugins: [tailwindcss()],
  },
  app: {
    head: {
      htmlAttrs: { lang: 'fr' },
      title: 'MesSeances - Vos séances, au bon moment',
      meta: [
        {
          name: 'description',
          content:
            'Les horaires des séances de cinéma partout en France : trouvez vos films, vos cinémas et les séances qui tiennent dans votre créneau.',
        },
        { name: 'robots', content: 'noindex,follow' },
        { name: 'theme-color', content: '#FCFAF8' },
      ],
      link: [
        { rel: 'icon', href: '/favicon.ico', sizes: '48x48' },
        { rel: 'icon', href: '/favicon.svg', type: 'image/svg+xml' },
        {
          rel: 'apple-touch-icon',
          href: '/apple-touch-icon-180x180.png',
          sizes: '180x180',
        },
        {
          rel: 'alternate',
          type: 'text/plain',
          href: '/llms.txt',
          title: 'Guide MesSeances pour agents IA (llms.txt)',
        },
      ],
    },
  },
  pwa: {
    strategies: 'generateSW',
    registerType: 'prompt',
    registerWebManifestInRouteRules: true,
    includeAssets: [
      'favicon.svg',
      'favicon.ico',
      'apple-touch-icon-180x180.png',
    ],
    includeManifestIcons: true,
    client: {
      registerPlugin: false,
      installPrompt: false,
    },
    injectRegister: false,
    manifest: {
      name: 'MesSeances - Vos séances, au bon moment',
      short_name: 'MesSeances',
      description:
        'Les horaires des séances de cinéma partout en France : trouvez vos films, vos cinémas et les séances qui tiennent dans votre créneau.',
      lang: 'fr',
      start_url: '/',
      scope: '/',
      display: 'standalone',
      theme_color: '#FCFAF8',
      background_color: '#FCFAF8',
      icons: [
        { src: '/pwa-64x64.png', sizes: '64x64', type: 'image/png' },
        { src: '/pwa-192x192.png', sizes: '192x192', type: 'image/png' },
        {
          src: '/pwa-512x512.png',
          sizes: '512x512',
          type: 'image/png',
          purpose: 'any',
        },
        {
          src: '/maskable-icon-512x512.png',
          sizes: '512x512',
          type: 'image/png',
          purpose: 'maskable',
        },
      ],
    },
    workbox: {
      // Push and notification click handlers (public/sw-push.js).
      importScripts: ['/sw-push.js'],
      navigateFallback: null,
      globIgnores: [
        '**/*.html',
        '**/*_payload*',
        '**/api/**',
        '**/builds/latest.json',
      ],
      navigateFallbackDenylist: [
        /^\/(connexion|inscription|verification|finaliser|mot-de-passe-oublie|reinitialiser-mot-de-passe|compte)(\/|$)/i,
        /^\/api\/v1\/(auth|account)(\/|$)/i,
      ],
      runtimeCaching: [
        {
          urlPattern: ({ url, sameOrigin }) =>
            sameOrigin && url.pathname === '/_nuxt/builds/latest.json',
          handler: 'NetworkOnly',
          options: { fetchOptions: { cache: 'no-store' } },
        },
        {
          urlPattern:
            /\/(connexion|inscription|verification|finaliser|mot-de-passe-oublie|reinitialiser-mot-de-passe|compte)(\/|$)|\/api\/v1\/(auth|account)(\/|$)/i,
          handler: 'NetworkOnly',
        },
      ],
    },
  },
  runtimeConfig: {
    apiBase: 'http://localhost:8080',
    internalApiSharedSecret: '',
    // Request header holding the visitor address, overwritten by the reverse
    // proxy on every request. Empty uses the socket peer.
    clientIpHeader: '',
    // Private port of the Prometheus metrics; empty disables them.
    metricsPort: '',
    public: {
      appVersion: process.env.NUXT_PUBLIC_APP_VERSION || 'dev',
      apiBase: '',
      siteUrl: 'http://localhost:3000',
      umamiScriptUrl: '',
      umamiWebsiteId: '',
    },
  },
  typescript: {
    strict: true,
    typeCheck: true,
  },
})
