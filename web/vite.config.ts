import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

export default defineConfig({
  plugins: [react()],
  // Each page is its own HTML file, so any static host can serve /privacy/ and
  // /terms/ without being told to fall back to index.html.
  build: { rollupOptions: { input: ['index.html', 'account/index.html', 'privacy/index.html', 'terms/index.html'] } },
  server: {
    port: 5173,
    strictPort: true,
    // Used only by `npm run dev`. Nothing here is in the built site.
    proxy: { '/graphql': { target: 'http://127.0.0.1:8080' }, '/auth': { target: 'http://127.0.0.1:8080' } },
  },
})
