import type { VitePWAOptions } from 'vite-plugin-pwa'

// Has to match STYLE_PREVIEWS of the default style in lib/theme-styles.ts.
const THEME_COLOR = '#f2f2f7'
const BACKGROUND_COLOR = '#f2f2f7'

export const pwaOptions: Partial<VitePWAOptions> = {
  strategies: 'generateSW',
  registerType: 'prompt',
  injectRegister: false,
  includeAssets: ['favicon.ico', 'apple-touch-icon-180x180.png'],
  manifest: {
    id: '/',
    name: 'Rainy',
    short_name: 'Rainy',
    description: 'Rainy — 自托管音乐库 · Your self-hosted music library',
    lang: 'zh-CN',
    dir: 'ltr',
    start_url: '/',
    scope: '/',
    display: 'standalone',
    display_override: ['standalone', 'minimal-ui'],
    orientation: 'any',
    theme_color: THEME_COLOR,
    background_color: BACKGROUND_COLOR,
    categories: ['music', 'entertainment'],
    prefer_related_applications: false,
    launch_handler: { client_mode: ['focus-existing', 'auto'] },
    icons: [
      { src: 'pwa-64x64.png', sizes: '64x64', type: 'image/png' },
      { src: 'pwa-192x192.png', sizes: '192x192', type: 'image/png' },
      { src: 'pwa-512x512.png', sizes: '512x512', type: 'image/png', purpose: 'any' },
      { src: 'maskable-icon-512x512.png', sizes: '512x512', type: 'image/png', purpose: 'maskable' },
    ],
    shortcuts: [
      {
        name: 'Search · 搜索',
        short_name: 'Search',
        url: '/search',
        icons: [{ src: 'pwa-192x192.png', sizes: '192x192', type: 'image/png' }],
      },
      {
        name: 'Favorites · 收藏',
        short_name: 'Favorites',
        url: '/favorites',
        icons: [{ src: 'pwa-192x192.png', sizes: '192x192', type: 'image/png' }],
      },
    ],
  },
  workbox: {
    globPatterns: ['**/*.{js,css,html,svg,png,webp,ico,woff2,webmanifest}'],
    globIgnores: ['**/icon-source*.png'],
    cleanupOutdatedCaches: true,
    clientsClaim: true,
    navigateFallback: 'index.html',
    navigateFallbackDenylist: [/^\/api(\/|$)/, /^\/rest(\/|$)/],
    // Both paths of the covers: a page from before /api/v1 can still be open. No other /api route: <audio> Range requests and event streams are unreliable through a service worker.
    // urlPattern functions are serialised into sw.js, so they must be self-contained.
    runtimeCaching: [
      {
        urlPattern: ({ url, sameOrigin }) => sameOrigin && /^\/api\/(v1\/)?cover\//.test(url.pathname),
        handler: 'CacheFirst',
        options: {
          cacheName: 'rainy-covers',
          expiration: { maxEntries: 500, maxAgeSeconds: 60 * 60 * 24 * 30, purgeOnQuotaError: true },
          cacheableResponse: { statuses: [200] },
        },
      },
    ],
  },
  devOptions: {
    enabled: false,
  },
}
