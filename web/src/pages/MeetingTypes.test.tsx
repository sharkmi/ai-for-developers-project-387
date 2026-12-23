import { render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import MeetingTypes from './MeetingTypes'

const meetingType = {
  id: 'intro',
  title: 'Знакомство',
  description: 'Первый звонок',
  durationMinutes: 30,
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

describe('MeetingTypes', () => {
  it('показывает список типов: название, описание и длительность', async () => {
    mockFetch({ meetingTypes: [meetingType] })
    render(<MeetingTypes />)

    expect(
      await screen.findByRole('heading', { level: 1, name: 'Типы встреч' }),
    ).toBeDefined()
    expect(
      screen.getByRole('heading', { level: 2, name: 'Знакомство' }),
    ).toBeDefined()
    expect(screen.getByText('Первый звонок')).toBeDefined()
    expect(screen.getByText('Длительность: 30 мин')).toBeDefined()
  })

  it('показывает несколько типов в списке', async () => {
    mockFetch({
      meetingTypes: [
        meetingType,
        {
          id: 'deep',
          title: 'Глубокое интервью',
          description: 'Техническое собеседование',
          durationMinutes: 60,
        },
      ],
    })
    render(<MeetingTypes />)

    expect(
      await screen.findByRole('heading', { level: 2, name: 'Знакомство' }),
    ).toBeDefined()
    expect(
      screen.getByRole('heading', { level: 2, name: 'Глубокое интервью' }),
    ).toBeDefined()
    expect(screen.getByText('Длительность: 60 мин')).toBeDefined()
  })

  it('сообщает, если типов ещё нет', async () => {
    mockFetch({ meetingTypes: [] })
    render(<MeetingTypes />)
    expect(await screen.findByText('Пока нет типов встреч.')).toBeDefined()
  })

  it('показывает ошибку, если запрос не удался', async () => {
    mockFetch({ error: 'внутренняя ошибка сервера' }, 500)
    render(<MeetingTypes />)
    expect(
      await screen.findByText('внутренняя ошибка сервера'),
    ).toBeDefined()
  })
})
