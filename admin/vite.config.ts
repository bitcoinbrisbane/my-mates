import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

export default defineConfig({
  plugins: [react()],
  server: {
    port: 5174,
    strictPort: true,
    // Used only by `npm run dev`. Nothing here is in the built site.
    proxy: { '/graphql': { target: 'http://127.0.0.1:8080', headers: { 'X-Dev-User': 'alex', 'X-Dev-Admin': 'true' } } },
  },
})
