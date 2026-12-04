import { Outlet, ScrollRestoration } from 'react-router'

/**
 * Top-level route element: scroll restoration for the whole app (the document scrolls). It renders
 * before the page so its layout effect scrolls before the page's (`usePageVirtualizer`).
 */
export function RootLayout() {
  return (
    <>
      <ScrollRestoration />
      <Outlet />
    </>
  )
}
