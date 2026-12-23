import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import App from './App'

// Мок-ответ совместим с openapi-fetch: тело читается через response.text(),
// content-type — из response.headers (в jsdom полного Response нет).
function jsonMockResponse(body: unknown, status = 200) {
  return {
    ok: status >= 200 && status < 300,
    status,
    headers: {
      get: (name: string) => (name.toLowerCase() === 'content-type' ? 'application/json' : null),
    },
    text: async () => JSON.stringify(body),
    json: async () => body,
  }
}

function mockEmptyUpcoming() {
  vi.stubGlobal('fetch', vi.fn(async () => jsonMockResponse({ bookings: [] })))
}

// Типы встреч для тестов публичной ссылки: id — сегмент пути /<slug>.
const meetingTypes = [
  { id: 'intro', title: 'Знакомство', description: 'Первый звонок', durationMinutes: 30 },
]

// Ответ заглушки fetch: форма как у Response в браузере.
type MockResponse = ReturnType<typeof jsonMockResponse>

// Заглушка API: список типов встреч (публичная ссылка разбирается по нему).
// openapi-fetch передаёт в fetch объект Request, поэтому ветвимся по пути.
function mockMeetingTypesApi() {
  const fetchMock = vi.fn(async (request: Request) => {
    if (new URL(request.url).pathname === '/api/meeting-types') {
      return jsonMockResponse({ meetingTypes })
    }
    throw new Error(`неожиданный запрос: ${request.url}`)
  })
  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}

// Путь читается из window.location.pathname при монтировании приложения.
function stubPathname(pathname: string) {
  vi.stubGlobal('location', { ...window.location, pathname })
}

describe('App', () => {
  it('открывается с главной страницы', () => {
    render(<App />)
    expect(
      screen.getByRole('heading', { level: 1, name: 'Календарь звонков' }),
    ).toBeDefined()
  })

  it('открывает запись с типом встречи по публичной ссылке', async () => {
    stubPathname('/intro')
    mockMeetingTypesApi()
    render(<App />)

    // Фаза выбора типа пропущена: запись открыта сразу на выборе слота.
    expect(
      await screen.findByRole('heading', { level: 1, name: 'Запись на звонок' }),
    ).toBeDefined()
    expect(
      screen.queryByRole('heading', { level: 2, name: 'Выберите тип встречи' }),
    ).toBeNull()
    // Выбранный тип виден в информации о записи.
    expect(screen.getByText('Знакомство')).toBeDefined()
    expect(screen.getByRole('button', { name: 'Изменить тип' })).toBeDefined()
  })

  it('неизвестный slug ведёт на главную страницу', async () => {
    stubPathname('/unknown')
    const fetchMock = mockMeetingTypesApi()
    render(<App />)
    expect(
      screen.getByRole('heading', { level: 1, name: 'Календарь звонков' }),
    ).toBeDefined()
    // Даём разбору ссылки завершиться: дожидаемся отправки запроса типов
    // встреч и его ответа, после чего остаёмся на главной.
    await waitFor(() => {
      expect(fetchMock.mock.calls.length).toBeGreaterThan(0)
      const request = fetchMock.mock.calls[0][0] as Request
      expect(new URL(request.url).pathname).toBe('/api/meeting-types')
    })
    expect(
      screen.queryByRole('heading', { level: 1, name: 'Запись на звонок' }),
    ).toBeNull()
  })

  it('переход по навигации после открытия по ссылке открывает обычный выбор типа', async () => {
    stubPathname('/intro')
    mockMeetingTypesApi()
    render(<App />)
    expect(
      await screen.findByRole('heading', { level: 1, name: 'Запись на звонок' }),
    ).toBeDefined()

    // На главную и обратно — уже без предвыбора по ссылке.
    fireEvent.click(screen.getByRole('button', { name: /Calendar/ }))
    fireEvent.click(screen.getByRole('button', { name: 'Записаться' }))
    expect(
      await screen.findByRole('heading', { level: 2, name: 'Выберите тип встречи' }),
    ).toBeDefined()
  })

  it('переход по навигации во время запроса типов встреч отменяет разбор публичной ссылки', async () => {
    stubPathname('/intro')
    // Ответ на запрос типов встреч приходит по команде теста: гость успевает
    // перейти по навигации раньше, чем приложение разберёт ссылку.
    let resolveTypes: (response: MockResponse) => void = () => {}
    const typesResponse = new Promise<MockResponse>((resolve) => {
      resolveTypes = resolve
    })
    vi.stubGlobal(
      'fetch',
      vi.fn(async (request: Request) => {
        const pathname = new URL(request.url).pathname
        if (pathname === '/api/meeting-types') return typesResponse
        if (pathname === '/api/bookings/upcoming') {
          return jsonMockResponse({ bookings: [] })
        }
        throw new Error(`неожиданный запрос: ${request.url}`)
      }),
    )
    render(<App />)

    // Гость переходит по навигации, пока запрос типов встреч не разрешился
    // (на главной одноимённые кнопки навигации и hero — берём кнопку навигации).
    fireEvent.click(
      within(screen.getByRole('navigation')).getByRole('button', {
        name: 'Предстоящие события',
      }),
    )
    expect(
      await screen.findByRole('heading', { level: 1, name: 'Предстоящие события' }),
    ).toBeDefined()

    // Поздний ответ API: разбор публичной ссылки уже не действует —
    // приложение остаётся на странице, куда перешёл гость.
    await act(async () => {
      resolveTypes(jsonMockResponse({ meetingTypes }))
    })
    expect(
      screen.queryByRole('heading', { level: 1, name: 'Запись на звонок' }),
    ).toBeNull()
    expect(
      screen.getByRole('heading', { level: 1, name: 'Предстоящие события' }),
    ).toBeDefined()
  })

  it('переключается между разделами и возвращается на главную', async () => {
    mockEmptyUpcoming()
    render(<App />)

    fireEvent.click(screen.getByRole('button', { name: 'Записаться' }))
    expect(
      await screen.findByRole('heading', { level: 1, name: 'Запись на звонок' }),
    ).toBeDefined()

    fireEvent.click(screen.getByRole('button', { name: 'Предстоящие события' }))
    expect(await screen.findByText('Пока нет записей на звонок.')).toBeDefined()

    fireEvent.click(screen.getByRole('button', { name: /Calendar/ }))
    expect(
      screen.getByRole('heading', { level: 1, name: 'Календарь звонков' }),
    ).toBeDefined()
  })

  it('кнопки-призывы главной страницы переключают разделы', async () => {
    mockEmptyUpcoming()
    render(<App />)

    fireEvent.click(screen.getByRole('button', { name: 'Записаться на звонок' }))
    expect(
      await screen.findByRole('heading', { level: 1, name: 'Запись на звонок' }),
    ).toBeDefined()

    fireEvent.click(screen.getByRole('button', { name: /Calendar/ }))
    // На главной одноимённые кнопки навигации и hero — ищем CTA внутри main.
    fireEvent.click(
      within(screen.getByRole('main')).getByRole('button', {
        name: 'Предстоящие события',
      }),
    )
    expect(await screen.findByText('Пока нет записей на звонок.')).toBeDefined()
  })

  it('открывает публичный список типов встреч', async () => {
    mockMeetingTypesApi()
    render(<App />)

    fireEvent.click(screen.getByRole('button', { name: 'Типы встреч' }))
    expect(
      await screen.findByRole('heading', { level: 2, name: 'Знакомство' }),
    ).toBeDefined()
  })

  it('открывает раздел Владельца с формой создания типа', async () => {
    mockEmptyUpcoming()
    render(<App />)

    fireEvent.click(screen.getByRole('button', { name: 'Владелец' }))
    expect(
      await screen.findByRole('heading', { level: 1, name: 'Владелец' }),
    ).toBeDefined()
    expect(screen.getByRole('button', { name: 'Создать' })).toBeDefined()
  })
})