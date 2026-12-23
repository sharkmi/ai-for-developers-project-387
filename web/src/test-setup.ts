/// <reference types="node" />
// Часовой пояс тестов фиксирован: пояс Гостя — пояс браузера, и форматирование
// времени не должно зависеть от машины разработчика (исследование #3).
process.env.TZ = 'America/New_York'

import { afterEach, vi } from 'vitest'
import { cleanup } from '@testing-library/react'

// RTL не регистрирует очистку DOM автоматически, пока выключены глобальные
// хуки vitest, поэтому чистим явно после каждого теста.
afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})
