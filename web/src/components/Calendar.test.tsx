import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import Calendar from './Calendar'

const MONTHS = [
  'январь',
  'февраль',
  'март',
  'апрель',
  'май',
  'июнь',
  'июль',
  'август',
  'сентябрь',
  'октябрь',
  'ноябрь',
  'декабрь',
]

function titleOf(date: Date): string {
  return `${MONTHS[date.getMonth()]} ${date.getFullYear()} г.`
}

function dayButtons(): HTMLButtonElement[] {
  return screen.getAllByRole('button', { name: /^\d{1,2}$/ })
}

function keyOf(date: Date): string {
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`
}

describe('Calendar', () => {
  it('показывает текущий месяц и дни недели', () => {
    render(<Calendar selected={null} onSelect={() => {}} />)
    expect(screen.getByText(titleOf(new Date()))).toBeDefined()
    for (const weekday of ['пн', 'вт', 'ср', 'чт', 'пт', 'сб', 'вс']) {
      expect(screen.getByText(weekday)).toBeDefined()
    }
  })

  it('активны только дни окна записи', () => {
    // Окно записи: [сегодня, сегодня + 13] (решение D1).
    const today = new Date()
    const last = new Date(today)
    last.setDate(last.getDate() + 13)
    render(
      <Calendar
        selected={null}
        onSelect={() => {}}
        minDate={keyOf(today)}
        maxDate={keyOf(last)}
      />,
    )

    const year = today.getFullYear()
    const month = String(today.getMonth() + 1).padStart(2, '0')
    for (const button of dayButtons()) {
      const day = String(button.textContent).padStart(2, '0')
      const key = `${year}-${month}-${day}`
      const inWindow = key >= keyOf(today) && key <= keyOf(last)
      expect(button.disabled, `день ${day}: окно [${keyOf(today)}, ${keyOf(last)}]`).toBe(!inWindow)
    }
  })

  it('навигация ограничена окном записи', () => {
    const today = new Date()
    const last = new Date(today)
    last.setDate(last.getDate() + 13)
    render(
      <Calendar
        selected={null}
        onSelect={() => {}}
        minDate={keyOf(today)}
        maxDate={keyOf(last)}
      />,
    )

    // Прошлый месяц недостижим: окно начинается с сегодняшнего дня.
    expect(
      screen.getByRole<HTMLButtonElement>('button', { name: 'Предыдущий месяц' }).disabled,
    ).toBe(true)

    // Следующий месяц достижим, только если окно затягивает в него.
    const nextMonthStart = new Date(today.getFullYear(), today.getMonth() + 1, 1)
    const nextReachable = keyOf(nextMonthStart) <= keyOf(last)
    expect(
      screen.getByRole<HTMLButtonElement>('button', { name: 'Следующий месяц' }).disabled,
    ).toBe(!nextReachable)
  })

  it('вызывает onSelect с ключом YYYY-MM-DD при выборе дня', () => {
    const onSelect = vi.fn()
    render(<Calendar selected={null} onSelect={onSelect} />)
    const now = new Date()
    const enabled = dayButtons().filter((b) => !b.disabled)
    const day = Number(enabled[0].textContent)
    fireEvent.click(enabled[0])
    const month = String(now.getMonth() + 1).padStart(2, '0')
    const dayKey = String(day).padStart(2, '0')
    expect(onSelect).toHaveBeenCalledWith(
      `${now.getFullYear()}-${month}-${dayKey}`,
    )
  })

  it('подсвечивает выбранный день', () => {
    const now = new Date()
    const pad = (n: number) => String(n).padStart(2, '0')
    const key = `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`
    render(<Calendar selected={key} onSelect={() => {}} />)
    const todayButton = dayButtons().find(
      (b) => Number(b.textContent) === now.getDate(),
    )
    expect(todayButton?.className).toContain('selected')
  })

  it('переключает месяцы кнопками навигации', () => {
    render(<Calendar selected={null} onSelect={() => {}} />)
    const now = new Date()

    fireEvent.click(screen.getByRole('button', { name: 'Следующий месяц' }))
    const next = new Date(now.getFullYear(), now.getMonth() + 1, 1)
    expect(screen.getByText(titleOf(next))).toBeDefined()

    fireEvent.click(screen.getByRole('button', { name: 'Предыдущий месяц' }))
    expect(screen.getByText(titleOf(now))).toBeDefined()
  })
})
