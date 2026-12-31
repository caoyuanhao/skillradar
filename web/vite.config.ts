/// <reference types="vitest/config" />
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// Same-origin paths in dev; nginx.conf mirrors these in the container.
const svc = (name: string, port: number) => ({
  [`/svc/${name}`]: {
    target: `http://localhost:${port}`,
    changeOrigin: true,
    rewrite: (path: string) => path.replace(new RegExp(`^/svc/${name}`), ''),
  },
})

export default defineConfig({
  plugins: [react()],
  server: {
    proxy: {
      '/api': { target: 'http://localhost:8080', changeOrigin: true },
      '/graphql': { target: 'http://localhost:8080', changeOrigin: true },
      ...svc('core-api', 8080),
      ...svc('ingestion', 8081),
      ...svc('judge', 8082),
      ...svc('analytics', 8001),
      ...svc('interview', 8002),
    },
  },
  test: {
    environment: 'node',
    setupFiles: './src/test-setup.ts',
    testTimeout: 15_000,
  },
})
