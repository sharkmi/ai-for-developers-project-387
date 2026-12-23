import { describe, expect, it, vi } from 'vitest'
import {
  ApiError,
  createBooking,
  createMeetingType,
  fetchMeetingTypes,
  fetchSlots,
  fetchUpcoming,
} from './api'

// Мок-ответ совместим с openapi-fetch: он читает тело через response.text()
// и content-type из response.headers (в jsdom полного Response нет).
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

// openapi-fetch передаёт в fetch объект Request (абсолютный URL, метод и тело
// внутри), а не пару (url, init). Достаём Request из записи вызова.
function firstRequest(fetchMock: ReturnType<typeof vi.fn>): Request {
  return fetchMock.mock.calls[0][0] as Request
}

describe('api', () => {
  it('fetchSlots запрашивает сетку слотов дня и типа и получает пояс Владельца', async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValue(jsonResponse({ slots: [], timeZone: 'Europe/Moscow' }))
    vi.stubGlobal('fetch', fetchMock)

    const data = await fetchSlots('2026-03-28', 'intro')

    expect(data.slots).toEqual([])
    expect(data.timeZone).toBe('Europe/Moscow')
    expect(fetchMock).toHaveBeenCalledOnce()
    const url = new URL(firstRequest(fetchMock).url)
    expect(url.pathname).toBe('/api/slots')
    expect(url.searchParams.get('date')).toBe('2026-03-28')
    expect(url.searchParams.get('id')).toBe('intro')
  })

  it('createBooking отправляет POST с днём, моментом начала, типом и данными Гостя', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ booking: { id: 1 } }, 201))
    vi.stubGlobal('fetch', fetchMock)

    await createBooking({
      date: '2026-03-28',
      start: '2026-03-28T06:00:00Z',
      meetingTypeId: 'intro',
      name: 'Иван',
      email: 'ivan@example.com',
      comment: 'Позвоните за 10 минут',
    })

    const request = firstRequest(fetchMock)
    expect(new URL(request.url).pathname).toBe('/api/bookings')
    expect(request.method).toBe('POST')
    expect(JSON.parse(await request.text())).toEqual({
      date: '2026-03-28',
      start: '2026-03-28T06:00:00Z',
      meetingTypeId: 'intro',
      name: 'Иван',
      email: 'ivan@example.com',
      comment: 'Позвоните за 10 минут',
    })
  })

  it('fetchUpcoming запрашивает предстоящие брони', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ bookings: [] }))
    vi.stubGlobal('fetch', fetchMock)

    const data = await fetchUpcoming()

    expect(data.bookings).toEqual([])
    expect(new URL(firstRequest(fetchMock).url).pathname).toBe('/api/bookings/upcoming')
  })

  it('бросает ApiError с сообщением сервера', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(jsonResponse({ error: 'слот уже занят' }, 409)))

    const error: unknown = await createBooking({
      date: '2026-03-28',
      start: '2026-03-28T06:00:00Z',
      meetingTypeId: 'intro',
      name: 'Иван',
      email: 'ivan@example.com',
    }).catch((e: unknown) => e)

    expect(error).toBeInstanceOf(ApiError)
    expect((error as ApiError).status).toBe(409)
    expect((error as ApiError).message).toBe('слот уже занят')
  })

  it('использует сообщение по умолчанию, если тело ответа не JSON', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue({
        ok: false,
        status: 500,
        headers: {
          get: (name: string) => (name.toLowerCase() === 'content-type' ? 'text/plain' : null),
        },
        text: async () => 'внутренняя ошибка сервера',
        json: async () => {
          throw new Error('не JSON')
        },
      }),
    )

    const error: unknown = await fetchUpcoming().catch((e: unknown) => e)

    expect(error).toBeInstanceOf(ApiError)
    expect((error as ApiError).status).toBe(500)
    expect((error as ApiError).message).toBe('Ошибка запроса: 500')
  })

  it('fetchMeetingTypes запрашивает публичный список типов встреч', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ meetingTypes: [] }))
    vi.stubGlobal('fetch', fetchMock)

    const data = await fetchMeetingTypes()

    expect(data.meetingTypes).toEqual([])
    expect(new URL(firstRequest(fetchMock).url).pathname).toBe('/api/meeting-types')
  })

  it('createMeetingType отправляет POST с телом JSON', async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValue(jsonResponse({ meetingType: { id: 'intro' } }, 201))
    vi.stubGlobal('fetch', fetchMock)

    await createMeetingType({
      id: 'intro',
      title: 'Знакомство',
      description: 'Первый звонок',
      durationMinutes: 30,
    })

    const request = firstRequest(fetchMock)
    expect(new URL(request.url).pathname).toBe('/api/meeting-types')
    expect(request.method).toBe('POST')
    expect(JSON.parse(await request.text())).toEqual({
      id: 'intro',
      title: 'Знакомство',
      description: 'Первый звонок',
      durationMinutes: 30,
    })
  })
})