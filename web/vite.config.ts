import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

export default defineConfig({
  plugins: [react()],
  // `make api` serves it. In production Firebase Hosting forwards /api instead.
  server: { proxy: { '/api': 'http://localhost:8080' } },
})
