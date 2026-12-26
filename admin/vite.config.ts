import react from '@vitejs/plugin-react'
import { defineConfig, loadEnv } from 'vite'

export default defineConfig(({ mode }) => {
  // `npm run dev` signs every request in as the admin "alex", with the API's
  // development headers. To try the real passkey sign-in, run it with
  // SIGN_IN=1: then you need an account that is in the admins table.
  const real = loadEnv(mode, '.', 'SIGN_IN').SIGN_IN
  const api = { target: 'http://127.0.0.1:8080', headers: real ? undefined : { 'X-Dev-User': 'alex', 'X-Dev-Admin': 'true' } }
  return {
    plugins: [react()],
    server: {
      port: 5174,
      strictPort: true,
      // Used only by `npm run dev`. Nothing here is in the built site.
      proxy: { '/graphql': api, '/auth': api },
    },
  }
})
