import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import '@fontsource-variable/overpass'
import { Account } from './Account'
import { Home } from './Home'
import { Layout } from './Layout'
import { Privacy, Terms } from './Legal'
import './style.css'

// The HTML file that was served decides the page: see vite.config.ts.
const path = location.pathname.replace(/\/(index\.html)?$/, '')
const page = path === '/account' ? <Account /> : path === '/privacy' ? <Privacy /> : path === '/terms' ? <Terms /> : <Home />

createRoot(document.getElementById('root')!).render(<StrictMode><Layout>{page}</Layout></StrictMode>)
