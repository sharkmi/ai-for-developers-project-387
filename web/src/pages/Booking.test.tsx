import { fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import Booking from './Booking'

// Слоты — моменты RFC3339 в UTC; в зафиксированном поясе тестов
// (America/New_York, EDT = UTC-4) 13:00Z — это 09:00 местного времени.
const slots = [
  { start: '2026-03-28T13:00:00Z', end: '2026-03-28T13:30:00Z', status: 'available' },
  { start: '2026-03-28T13:30:00Z', end: '2026-03-28T14:00:00Z', status: 'available' },
]
const ownerTimeZone = 'Europe/Moscow'

const meetingTypes = [
  { id: 'intro', title: 'Знакомство', description: 'Первый звонок', durationMinutes: 30 },
]

// Мок-ответ совместим с openapi-fetch: тело читается через response.text(),
// content-type — из response.headers (в jsdom полного Response нет).
function jsonResponse(body: unknown, status = 200) {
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

// Заглушка API: типы встреч и слоты всегда свободные; бронь либо создаётся,
// либо (в режиме conflict) получает 409. openapi-fetch передаёт в fetch
// объект Request, поэтому ветвимся по пути и методу запроса.
function mockApi(options: { conflict?: boolean } = {}) {
  const fetchMock = vi.fn(async (request: Request) => {
    const url = new URL(request.url)
    if (url.pathname === '/api/meeting-types') {
      return jsonResponse({ meetingTypes })
    }
    if (url.pathname === '/api/slots') {
      return jsonResponse({ slots, timeZone: ownerTimeZone })
    }
    if (url.pathname === '/api/bookings' && request.method === 'POST') {
      if (options.conflict) {
        return jsonResponse({ error: 'слот уже занят' }, 409)
      }
      return jsonResponse({ booking: {} }, 201)
    }
    throw new Error(`неожиданный запрос: ${request.url}`)
  })
  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}

function enabledDayButton(): HTMLButtonElement {
  const days = screen.getAllByRole<HTMLButtonElement>('button', {
    name: /^\d{1,2}$/,
  })
  const enabled = days.find((button) => !button.disabled)
  if (!enabled) throw new Error('в календаре не осталось доступных дней')
  return enabled
}

// Проходит шаги «выбор типа → выбор дня → выбор слота» до формы брони.
async function reachBookingForm() {
  // Список типов загружается асинхронно.
  fireEvent.click(await screen.findByRole('button', { name: 'Выбрать' }))
  fireEvent.click(enabledDayButton())
  expect(await screen.findByText('09:00 — 09:30')).toBeDefined()
  fireEvent.click(screen.getByRole('button', { name: /09:00/ }))
  expect(await screen.findByText('Данные для брони')).toBeDefined()
}

describe('Booking', () => {
  beforeEach(() => {
    // «Сейчас» фиксировано раньше тестовых слотов (2026-03-28): прошедшие
    // слоты в UI недоступны (спека #12, история 11), а календарь открыт
    // на март 2026. Фейкается только Date — таймеры RTL остаются настоящими.
    vi.useFakeTimers({ now: new Date('2026-03-27T12:00:00Z').getTime(), toFake: ['Date'] })
  })
  afterEach(() => {
    vi.useRealTimers()
  })

  it('показывает выбор типа встречи', async () => {
    mockApi()
    render(<Booking />)
    expect(
      screen.getByRole('heading', { level: 1, name: 'Запись на звонок' }),
    ).toBeDefined()
    expect(
      await screen.findByRole('heading', { level: 2, name: 'Выберите тип встречи' }),
    ).toBeDefined()
    expect(screen.getByRole('heading', { level: 3, name: 'Знакомство' })).toBeDefined()
    expect(screen.getByText('Первый звонок')).toBeDefined()
    expect(screen.getByText('Длительность: 30 мин')).toBeDefined()
  })

  it('бронирует слот от выбора типа до экрана успеха', async () => {
    const fetchMock = mockApi()
    render(<Booking />)

    await reachBookingForm()

    // Имя и email обязательны, комментарий необязателен.
    fireEvent.change(screen.getByLabelText('Имя'), { target: { value: 'Иван' } })
    fireEvent.change(screen.getByLabelText('Email'), {
      target: { value: 'ivan@example.com' },
    })
    fireEvent.change(screen.getByLabelText('Комментарий'), {
      target: { value: 'Позвоните за 10 минут' },
    })

    fireEvent.click(screen.getByRole('button', { name: 'Забронировать' }))
    expect(await screen.findByText('Бронь подтверждена. До встречи!')).toBeDefined()
    // Экран успеха — без ссылки-токена (ADR 0005): ссылок на странице нет.
    expect(screen.queryAllByRole('link')).toHaveLength(0)

    // Слоты запрошены для выбранного типа встречи.
    const slotsCall = fetchMock.mock.calls.find(([request]) =>
      new URL((request as Request).url).pathname === '/api/slots',
    )
    expect(slotsCall).toBeDefined()
    const slotsUrl = new URL((slotsCall![0] as Request).url)
    expect(slotsUrl.searchParams.get('id')).toBe('intro')

    // Бронь отправлена с днём Владельца, моментом начала слота в RFC3339,
    // типом встречи и данными Гостя.
    const post = fetchMock.mock.calls.find(([request]) => (request as Request).method === 'POST')
    expect(post).toBeDefined()
    const body = JSON.parse(await (post![0] as Request).text()) as Record<string, string>
    expect(body.start).toBe('2026-03-28T13:00:00Z')
    expect(body.meetingTypeId).toBe('intro')
    expect(body.name).toBe('Иван')
    expect(body.email).toBe('ivan@example.com')
    expect(body.comment).toBe('Позвоните за 10 минут')
    expect(body.date).toMatch(/^\d{4}-\d{2}-\d{2}$/)
  })

  it('календарь активен только в окне записи', async () => {
    mockApi()
    render(<Booking />)

    fireEvent.click(await screen.findByRole('button', { name: 'Выбрать' }))

    // Окно начинается с сегодняшнего дня: прошлый месяц недостижим,
    // сегодняшний день активен.
    expect(
      screen.getByRole<HTMLButtonElement>('button', { name: 'Предыдущий месяц' }).disabled,
    ).toBe(true)
    const today = new Date().getDate()
    const todayButton = screen
      .getAllByRole<HTMLButtonElement>('button', { name: /^\d{1,2}$/ })
      .find((button) => Number(button.textContent) === today)
    expect(todayButton?.disabled).toBe(false)
  })

  it('прошедший слот сегодняшнего дня недоступен, будущий — доступен', async () => {
    mockApi()
    // «Сейчас» — 09:15 дня тестовых слотов (пояс тестов America/New_York):
    // слот 09:00 уже начался, слот 09:30 ещё в будущем.
    vi.setSystemTime(new Date('2026-03-28T13:15:00Z'))
    render(<Booking />)

    fireEvent.click(await screen.findByRole('button', { name: 'Выбрать' }))
    fireEvent.click(enabledDayButton())
    expect(await screen.findByText('09:00 — 09:30')).toBeDefined()

    const past = screen.getByRole<HTMLButtonElement>('button', { name: /^09:00/ })
    expect(past.disabled).toBe(true)
    expect(screen.getByText('Прошёл')).toBeDefined()

    const future = screen.getByRole<HTMLButtonElement>('button', { name: /^09:30/ })
    expect(future.disabled).toBe(false)
    expect(screen.getByText('Свободно')).toBeDefined()
  })

  it('имя и email обязательны, комментарий необязателен', async () => {
    const fetchMock = mockApi()
    render(<Booking />)

    await reachBookingForm()

    const nameInput = screen.getByLabelText('Имя')
    const emailInput = screen.getByLabelText('Email')
    const commentInput = screen.getByLabelText('Комментарий')
    expect((nameInput as HTMLInputElement).required).toBe(true)
    expect((emailInput as HTMLInputElement).required).toBe(true)
    expect((commentInput as HTMLTextAreaElement).required).toBe(false)

    // Пустая форма не отправляется: имени нет — брони нет.
    fireEvent.click(screen.getByRole('button', { name: 'Забронировать' }))
    const post = fetchMock.mock.calls.find(([request]) => (request as Request).method === 'POST')
    expect(post).toBeUndefined()
  })

  it('возвращает к выбору слота при конфликте 409', async () => {
    mockApi({ conflict: true })
    render(<Booking />)

    await reachBookingForm()

    fireEvent.change(screen.getByLabelText('Имя'), { target: { value: 'Иван' } })
    fireEvent.change(screen.getByLabelText('Email'), {
      target: { value: 'ivan@example.com' },
    })
    fireEvent.click(screen.getByRole('button', { name: 'Забронировать' }))

    expect(
      await screen.findByText('Этот слот уже заняли. Выберите другой.'),
    ).toBeDefined()
    expect(screen.queryByText('Данные для брони')).toBeNull()
  })
})
