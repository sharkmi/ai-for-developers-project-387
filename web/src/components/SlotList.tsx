import type { Slot } from '../api'
import { formatTime, isPast } from '../time'

interface Props {
  slots: Slot[] | null
  loading: boolean
  selected: string | null
  onSelect: (start: string) => void
}

export default function SlotList({ slots, loading, selected, onSelect }: Props) {
  if (loading) return <p className="hint">Загрузка слотов…</p>
  if (!slots) return <p className="hint">Выберите дату в календаре.</p>
  if (slots.length === 0) return <p className="hint">Нет слотов на этот день.</p>

  return (
    <ul className="slots">
      {slots.map((slot) => {
        const taken = slot.status === 'taken'
        // Прошедший слот — слот свободного статуса, начавшийся раньше
        // текущего момента Гостя (пояс браузера). Сервер остаётся
        // авторитетным: он отклоняет бронь прошедшего слота (400,
        // domain.ErrPastSlot); проверка в UI — только удобство
        // (спека #12, история 11).
        const past = !taken && isPast(slot.start)
        const available = !taken && !past
        return (
          <li key={slot.start}>
            <button
              type="button"
              disabled={!available}
              className={[
                'slot',
                selected === slot.start ? 'selected' : '',
                taken ? 'taken' : past ? 'past' : '',
              ].join(' ')}
              onClick={() => onSelect(slot.start)}
            >
              <span className="slot-time">
                {formatTime(slot.start)} — {formatTime(slot.end)}
              </span>
              <span className="slot-status">
                {taken ? 'Занято' : past ? 'Прошёл' : 'Свободно'}
              </span>
            </button>
          </li>
        )
      })}
    </ul>
  )
}
