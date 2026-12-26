import type { ReactNode } from 'react'

// Set VITE_APP_STORE_URL when the app is in the App Store. Until then the
// site says the app is on its way and links nowhere.
const APP_STORE_URL: string | undefined = import.meta.env.VITE_APP_STORE_URL

export function AppStoreLink({ light = false }: { light?: boolean }) {
  const look = light ? 'button light' : 'button go'
  if (!APP_STORE_URL) return <span className={`${look} soon`}>Coming soon to iPhone</span>
  return <a className={look} href={APP_STORE_URL}>Get the iPhone app</a>
}

export function Layout({ children }: { children: ReactNode }) {
  return (
    <>
      <header className="top">
        <a className="brand" href="/">Mates Parking</a>
        <nav aria-label="Main">
          <a href="/#how">How it works</a>
          <a href="/#prices">Prices</a>
          <a href="/#covered">What’s covered</a>
          <a href="/account/">Your account</a>
        </nav>
      </header>
      <main>{children}</main>
      <footer>
        <div className="wrap foot">
          <strong>Mates Parking</strong>
          <nav aria-label="Footer">
            <a href="/privacy/">Privacy</a>
            <a href="/terms/">Terms</a>
          </nav>
        </div>
      </footer>
    </>
  )
}
