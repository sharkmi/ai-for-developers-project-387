import { useState } from 'react'

const WEEKDAYS = ['пн', 'вт', 'ср', 'чт', 'пт', 'сб', 'вс']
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

function toKey(year: number, month: number, day: number): string {
  return `${year}-${String(month + 1).padStart(2, '0')}-${String(day).padStart(2, '0')}`
}

// monthKey — месяц как порядковый номер: сравнение месяцев для навигации.
function monthKey(year: number, month: number): number {
  return year * 12 + month
}

// monthKeyFromDate — ключ месяца из строки YYYY-MM-DD.
function monthKeyFromDate(key: string): number {
  return monthKey(Number(key.slice(0, 4)), Number(key.slice(5, 7)) - 1)
}

interface Props {
  selected: string | null
  onSelect: (date: string) => void
  // Окно записи: первый и последний активные дни (YYYY-MM-DD, включительно).
  // Дни вне окна неактивны; без границ месяц не ограничен.
  minDate?: string
  maxDate?: string
}

export default function Calendar({ selected, onSelect, minDate, maxDate }: Props) {
  // Начальный месяц — текущий месяц Гостя; вычисляется при рендере, а не
  // при загрузке модуля, чтобы календарь открывался на актуальный месяц.
  const [view, setView] = useState(() => {
    const today = new Date()
    return { year: today.getFullYear(), month: today.getMonth() }
  })

  // Понедельник — первый день недели.
  const firstWeekday = (new Date(view.year, view.month, 1).getDay() + 6) % 7
  const daysInMonth = new Date(view.year, view.month + 1, 0).getDate()

  const cells: (number | null)[] = [
    ...Array.from({ length: firstWeekday }, () => null),
    ...Array.from({ length: daysInMonth }, (_, i) => i + 1),
  ]

  // Навигация ограничена окном записи: соседний месяц достижим, только
  // если он пересекается с окном.
  const minMonth = minDate ? monthKeyFromDate(minDate) : null
  const maxMonth = maxDate ? monthKeyFromDate(maxDate) : null
  const prevDisabled = minMonth !== null && monthKey(view.year, view.month) - 1 < minMonth
  const nextDisabled = maxMonth !== null && monthKey(view.year, view.month) + 1 > maxMonth

  const prevMonth = () =>
    setView((v) =>
      v.month === 0 ? { year: v.year - 1, month: 11 } : { ...v, month: v.month - 1 },
    )
  const nextMonth = () =>
    setView((v) =>
      v.month === 11 ? { year: v.year + 1, month: 0 } : { ...v, month: v.month + 1 },
    )

  // День активен только внутри окна записи: ключи YYYY-MM-DD сравниваются
  // как строки — лексикографический порядок совпадает с хронологическим.
  const isOutsideWindow = (day: number) => {
    const key = toKey(view.year, view.month, day)
    if (minDate && key < minDate) return true
    if (maxDate && key > maxDate) return true
    return false
  }

  return (
    <div className="calendar">
      <div className="calendar-header">
        <button
          type="button"
          onClick={prevMonth}
          aria-label="Предыдущий месяц"
          disabled={prevDisabled}
        >
          ‹
        </button>
        <span className="calendar-title">
          {MONTHS[view.month]} {view.year} г.
        </span>
        <button
          type="button"
          onClick={nextMonth}
          aria-label="Следующий месяц"
          disabled={nextDisabled}
        >
          ›
        </button>
      </div>
      <div className="calendar-grid">
        {WEEKDAYS.map((w) => (
          <span key={w} className="calendar-weekday">
            {w}
          </span>
        ))}
        {cells.map((day, i) =>
          day === null ? (
            <span key={`empty-${i}`} />
          ) : (
            <button
              key={day}
              type="button"
              disabled={isOutsideWindow(day)}
              className={[
                'calendar-day',
                selected === toKey(view.year, view.month, day) ? 'selected' : '',
                isOutsideWindow(day) ? 'outside' : '',
              ].join(' ')}
              onClick={() => onSelect(toKey(view.year, view.month, day))}
            >
              {day}
            </button>
          ),
        )}
      </div>
    </div>
  )
}
