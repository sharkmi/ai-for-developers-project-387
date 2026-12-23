import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import Home from './Home'

function renderHome() {
  const onBook = vi.fn()
  const onUpcoming = vi.fn()
  render(<Home onBook={onBook} onUpcoming={onUpcoming} />)
  return { onBook, onUpcoming }
}

describe('Home', () => {
  it('показывает заголовок сервиса и целевые пути', () => {
    renderHome()
    expect(
      screen.getByRole('heading', { level: 1, name: 'Календарь звонков' }),
    ).toBeDefined()
    expect(
      screen.getByRole('heading', { level: 2, name: 'Владельцам' }),
    ).toBeDefined()
    expect(
      screen.getByRole('heading', { level: 2, name: 'Гостям' }),
    ).toBeDefined()
  })

  it('использует канонические термины домена', () => {
    renderHome()
    const text = (document.body.textContent ?? '').toLowerCase()
    for (const term of [
      'тип встречи',
      'публичной ссылкой',
      'доступность',
      'слот',
      'бронь',
    ]) {
      expect(text).toContain(term)
    }
    expect(screen.getByText('/{username}/{slug}')).toBeDefined()
  })

  it('честно очерчивает текущее состояние сервиса', () => {
    renderHome()
    const text = document.body.textContent ?? ''
    expect(text).toContain('Фиксированные 30-минутные слоты с 09:00 до 18:00')
    expect(text).toContain('двойная запись невозможна')
  })

  it('кнопки призывов ведут на существующие страницы', () => {
    const { onBook, onUpcoming } = renderHome()
    fireEvent.click(screen.getByRole('button', { name: 'Записаться на звонок' }))
    expect(onBook).toHaveBeenCalledOnce()
    fireEvent.click(screen.getByRole('button', { name: 'Предстоящие события' }))
    expect(onUpcoming).toHaveBeenCalledOnce()
  })
})
