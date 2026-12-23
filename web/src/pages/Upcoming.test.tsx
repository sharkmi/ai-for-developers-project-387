import { render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import Upcoming from './Upcoming'

// Моменты — RFC3339 в UTC; в зафиксированном поясе тестов
// (America/New_York) 13:00Z — это 09:00 EDT, 16:00Z — 12:00 EDT.
const upcomingBooking = {
  id: 1,
  meetingTypeId: 'intro',
  meetingType: {
    id: 'intro',
    title: 'Знакомство',
    description: 'Первый звонок',
    durationMinutes: 30,
  },
  guestName: 'Иван',
  guestEmail: 'ivan@example.com',
  comment: '',
  start: '2026-03-28T13:00:00Z',
  createdAt: '2026-03-27T16:00:00Z',
  status: 'upcoming',
}

// Прошедшая бронь: статус «завершена» вычисляется при чтении.
const completedBooking = {
  id: 2,
  meetingTypeId: 'deep',
  meetingType: {
    id: 'deep',
    title: 'Глубокое интервью',
    description: 'Техническое собеседование',
    durationMinutes: 60,
  },
  guestName: 'Анна',
  guestEmail: 'anna@example.com',
  comment: '',
  start: '2026-03-27T13:00:00Z',
  createdAt: '2026-03-26T16:00:00Z',
  status: 'completed',
}

function mockFetch(body: unknown, status = 200) {
  const fetchMock = vi.fn().mockResolvedValue({
    ok: status >= 200 && status < 300,
    status,
    // openapi-fetch читает тело через response.text() и content-type из headers.
    headers: {
      get: (name: string) => (name.toLowerCase() === 'content-type' ? 'application/json' : null),
    },
    text: async () => JSON.stringify(body),
    json: async () => body,
  })
  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}

describe('Upcoming', () => {
  it('показывает брони всех типов в одном списке: тип, день и время, данные Гостя', async () => {
    mockFetch({ bookings: [upcomingBooking, completedBooking] })
    render(<Upcoming />)

    // Тип виден у каждой брони: все типы в одном списке.
    expect(await screen.findByText('Знакомство')).toBeDefined()
    expect(screen.getByText('Глубокое интервью')).toBeDefined()
    // День и время — в часовом поясе Гостя.
    expect(screen.getByText('Слот: 28 марта 2026, 09:00')).toBeDefined()
    expect(screen.getByText('Слот: 27 марта 2026, 09:00')).toBeDefined()
    // Данные Гостя.
    expect(screen.getByText('Иван')).toBeDefined()
    expect(screen.getByText('ivan@example.com')).toBeDefined()
    expect(screen.getByText('Анна')).toBeDefined()
    expect(screen.getByText('anna@example.com')).toBeDefined()
  })

  it('показывает статус брони: предстоящая или завершена', async () => {
    mockFetch({ bookings: [upcomingBooking, completedBooking] })
    render(<Upcoming />)

    expect(await screen.findByText('Предстоящая')).toBeDefined()
    expect(screen.getByText('Завершена')).toBeDefined()
  })

  it('показывает Комментарий Гостя с подписью у предстоящей и завершённой Брони', async () => {
    mockFetch({
      bookings: [
        { ...upcomingBooking, comment: 'Обсуждение договора' },
        { ...completedBooking, comment: 'Итоги интервью' },
      ],
    })
    render(<Upcoming />)

    expect(await screen.findAllByText('Комментарий')).toHaveLength(2)
    expect(screen.getByText('Обсуждение договора')).toBeDefined()
    expect(screen.getByText('Итоги интервью')).toBeDefined()
  })

  it('сохраняет переносы строк и выводит разметку как обычный текст', async () => {
    const comment = 'Обсуждение договора\nУточнить детали <b>важно</b>'
    mockFetch({ bookings: [{ ...upcomingBooking, comment }] })
    const { container } = render(<Upcoming />)

    const commentText = await screen.findByText(/Обсуждение договора/)
    expect(commentText.textContent).toBe(comment)
    expect(container.querySelector('b')).toBeNull()
  })

  it('не показывает пустой и пробельный Комментарий', async () => {
    mockFetch({
      bookings: [
        { ...upcomingBooking, comment: '' },
        { ...completedBooking, comment: '   \n\t  ' },
      ],
    })
    render(<Upcoming />)

    expect(await screen.findByText('Знакомство')).toBeDefined()
    expect(screen.getByText('Глубокое интервью')).toBeDefined()
    expect(screen.queryByText('Комментарий')).toBeNull()
  })

  it('сообщает, если записей ещё нет', async () => {
    mockFetch({ bookings: [] })
    render(<Upcoming />)
    expect(await screen.findByText('Пока нет записей на звонок.')).toBeDefined()
  })

  it('показывает ошибку, если запрос не удался', async () => {
    mockFetch({ error: 'внутренняя ошибка сервера' }, 500)
    render(<Upcoming />)
    expect(
      await screen.findByText('внутренняя ошибка сервера'),
    ).toBeDefined()
  })
})
