import { defineConfig, devices } from '@playwright/test'

// Браузерный e2e-тест основного сценария бронирования. Playwright поднимает
// настоящий сервер (go run, база в памяти, порт 8081 — не конфликтует с dev на
// 8080) и гоняет сценарий в браузере без подмены ответов API бронирования.
export default defineConfig({
  testDir: './e2e',
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? 'github' : 'list',
  use: {
    baseURL: 'http://127.0.0.1:8081',
    trace: 'on-first-retry',
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }],
  webServer: {
    command: 'go run ./cmd/server -addr :8081 -db :memory:',
    cwd: '..',
    url: 'http://127.0.0.1:8081',
    reuseExistingServer: !process.env.CI,
    timeout: 120_000,
  },
})