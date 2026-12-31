import { Outlet, ScrollRestoration } from 'react-router'

/** Before the page, so its layout effect scrolls before the page's (`usePageVirtualizer`). */
export function RootLayout() {
  return (
    <>
      <ScrollRestoration />
      <Outlet />
    </>
  )
}
