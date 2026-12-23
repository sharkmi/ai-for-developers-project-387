import react from '@vitejs/plugin-react'
import { defineConfig } from 'vitest/config'

// https://vite.dev/config/
export default defineConfig({
  plugins: [react()],
  server: {
    // Запросы к API проксируются на Go-сервер во время разработки.
    proxy: {
      '/api': 'http://localhost:8080',
    },
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['./src/test-setup.ts'],
    // Юнит-тесты — *.test.ts(x) рядом с кодом в src/. Каталог e2e/ (браузерные
    // Playwright-тесты, *.spec.ts) vitest не трогает — их гоняет `make test-e2e`.
    include: ['src/**/*.test.ts', 'src/**/*.test.tsx'],
  },
})
