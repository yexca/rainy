/**
 * Routes (docs/architecture/contract.md §9.1). Every page module lives at
 * `src/features/<area>/pages/<name>-page.tsx` and default-exports its component; they are
 * lazy-loaded so each page is its own chunk.
 */
import type { ComponentType } from 'react'
import { Navigate, createBrowserRouter, type RouteObject } from 'react-router'

import { FullscreenLoader } from '@/components/spinner'
import { NotFoundPage, RouteErrorPage } from '@/components/status-pages'
import { AppShell } from '@/layouts/app-shell'
import { AuthLayout } from '@/layouts/auth-layout'
import { DemoOnly, GenreRedirect, GuestOnly, RequireAdmin, RequireAuth, RequireManager } from '@/layouts/guards'
import { RootLayout } from '@/layouts/root-layout'

type PageModule = { default: ComponentType }

/** `lazy` for a page module with a default export. */
function page(load: () => Promise<PageModule>): RouteObject['lazy'] {
  return async () => ({ Component: (await load()).default })
}

export const routes: RouteObject[] = [
  {
    id: 'root',
    element: <RootLayout />,
    errorElement: <RouteErrorPage />,
    hydrateFallbackElement: <FullscreenLoader />,
    children: [
      // ---- public (no shell)
      {
        element: <GuestOnly />,
        children: [
          {
            element: <AuthLayout />,
            children: [
              { path: 'login', lazy: page(() => import('@/features/auth/pages/login-page')) },
              { path: 'setup', lazy: page(() => import('@/features/auth/pages/setup-page')) },
            ],
          },
        ],
      },

      // ---- demo welcome notice (no shell; RequireAuth sends demo visitors here once)
      {
        element: <DemoOnly />,
        children: [
          {
            element: <AuthLayout />,
            children: [{ path: 'welcome', lazy: page(() => import('@/features/demo/pages/welcome-page')) }],
          },
        ],
      },

      // ---- signed in
      {
        element: <RequireAuth />,
        children: [
          {
            element: <AppShell />,
            children: [
              {
                // Page errors render inside the shell instead of replacing it.
                errorElement: <RouteErrorPage />,
                children: [
                  { index: true, lazy: page(() => import('@/features/library/pages/home-page')) },
                  { path: 'search', lazy: page(() => import('@/features/library/pages/search-page')) },
                  { path: 'library', lazy: page(() => import('@/features/library/pages/library-page')) },
                  { path: 'albums', lazy: page(() => import('@/features/library/pages/albums-page')) },
                  { path: 'albums/:id', lazy: page(() => import('@/features/library/pages/album-page')) },
                  { path: 'artists', lazy: page(() => import('@/features/library/pages/artists-page')) },
                  { path: 'artists/:id', lazy: page(() => import('@/features/library/pages/artist-page')) },
                  { path: 'songs', lazy: page(() => import('@/features/library/pages/songs-page')) },
                  { path: 'genres', element: <Navigate to="/albums" replace /> },
                  { path: 'genres/:name', element: <GenreRedirect /> },
                  { path: 'favorites', lazy: page(() => import('@/features/library/pages/favorites-page')) },
                  { path: 'playlists', lazy: page(() => import('@/features/library/pages/playlists-page')) },
                  { path: 'playlists/:id', lazy: page(() => import('@/features/library/pages/playlist-page')) },
                  { path: 'radio', lazy: page(() => import('@/features/library/pages/radio-page')) },
                  // A program show's album page, filed under Radio; the page moves an album to its other
                  // route once it is (or is no longer) a program.
                  { path: 'radio/programs', element: <Navigate to="/radio" replace /> },
                  { path: 'radio/programs/:id', lazy: page(() => import('@/features/library/pages/album-page')) },
                  { path: 'listening', lazy: page(() => import('@/features/library/pages/listening-page')) },
                  { path: 'daily', lazy: page(() => import('@/features/library/pages/daily-page')) },
                  { path: 'weekly', lazy: page(() => import('@/features/library/pages/weekly-page')) },
                  { path: 'settings', lazy: page(() => import('@/features/settings/pages/settings-page')) },
                  { path: 'settings/lastfm', lazy: page(() => import('@/features/settings/pages/lastfm-callback-page')) },
                  { path: 'settings/:tab', lazy: page(() => import('@/features/settings/pages/settings-page')) },
                  { path: 'about', lazy: page(() => import('@/features/settings/pages/about-page')) },
                  {
                    path: 'demo',
                    element: <DemoOnly />,
                    children: [{ index: true, lazy: page(() => import('@/features/demo/pages/demo-page')) }],
                  },
                  {
                    path: 'manage',
                    element: <RequireManager />,
                    children: [
                      { index: true, lazy: page(() => import('@/features/manage/pages/manage-page')) },
                      { path: 'sections', lazy: page(() => import('@/features/manage/pages/sections-page')) },
                      { path: 'folders', lazy: page(() => import('@/features/manage/pages/folders-page')) },
                      { path: 'upload', lazy: page(() => import('@/features/manage/pages/upload-page')) },
                      { path: 'links', lazy: page(() => import('@/features/manage/pages/links-page')) },
                      { path: 'online', lazy: page(() => import('@/features/manage/pages/online-page')) },
                      { path: 'review', lazy: page(() => import('@/features/manage/pages/review-page')) },
                      { path: 'groups', lazy: page(() => import('@/features/manage/pages/groups-page')) },
                      { path: 'names', lazy: page(() => import('@/features/manage/pages/names-page')) },
                      { path: 'doctor', lazy: page(() => import('@/features/manage/pages/doctor-page')) },
                      { path: 'trash', lazy: page(() => import('@/features/manage/pages/trash-page')) },
                      { path: 'history', lazy: page(() => import('@/features/manage/pages/history-page')) },
                    ],
                  },
                  {
                    path: 'admin',
                    element: <RequireAdmin />,
                    children: [
                      { index: true, element: <Navigate to="libraries" replace /> },
                      { path: 'users', lazy: page(() => import('@/features/admin/pages/users-page')) },
                      { path: 'libraries', lazy: page(() => import('@/features/admin/pages/libraries-page')) },
                      { path: 'settings', lazy: page(() => import('@/features/admin/pages/settings-page')) },
                      { path: 'settings/:tab', lazy: page(() => import('@/features/admin/pages/settings-page')) },
                      { path: 'status', lazy: page(() => import('@/features/admin/pages/status-page')) },
                    ],
                  },
                  { path: '*', element: <NotFoundPage /> },
                ],
              },
            ],
          },
        ],
      },
    ],
  },
]

export const router = createBrowserRouter(routes)
