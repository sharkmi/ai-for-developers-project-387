import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react'
import {
  ApiError,
  createBooking,
  fetchMeetingTypes,
  fetchSlots,
  type MeetingType,
  type Slot,
} from '../api'
import BookingSummary from '../components/BookingSummary'
import Calendar from '../components/Calendar'
import SlotList from '../components/SlotList'
import { formatDate, formatTime, guestTimeZone, weekdayName } from '../time'

// BOOKING_WINDOW_DAYS — окно записи: 14 календарных дней, начиная с
// сегодняшнего (решение D1). Сервер проверяет окно в поясе Владельца
// и отклоняет дату вне окна; календарь строится по дню Гостя (пояс браузера).
const BOOKING_WINDOW_DAYS = 14

type Phase = 'type' | 'choose' | 'form' | 'done'

// dateKey — ключ дня YYYY-MM-DD в локальном поясе.
function dateKey(date: Date): string {
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`
}

// bookingWindow — окно записи [сегодня, сегодня + 13] для календаря.
function bookingWindow(): { min: string; max: string } {
  const start = new Date()
  const end = new Date()
  end.setDate(end.getDate() + (BOOKING_WINDOW_DAYS - 1))
  return { min: dateKey(start), max: dateKey(end) }
}

interface Props {
  // Тип встречи, выбранный по публичной ссылке: фаза выбора типа
  // пропускается, запись открывается сразу на выборе слота.
  initialType?: MeetingType | null
}

export default function Booking({ initialType }: Props) {
  const [phase, setPhase] = useState<Phase>(initialType ? 'choose' : 'type')
  const [meetingTypes, setMeetingTypes] = useState<MeetingType[] | null>(null)
  const [selectedType, setSelectedType] = useState<MeetingType | null>(initialType ?? null)
  const [selectedDate, setSelectedDate] = useState<string | null>(null)
  // Момент начала выбранного слота — RFC3339 в UTC.
  const [selectedStart, setSelectedStart] = useState<string | null>(null)
  const [slots, setSlots] = useState<Slot[] | null>(null)
  // Часовой пояс Владельца из ответа API.
  const [ownerTimeZone, setOwnerTimeZone] = useState<string | null>(null)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)
  // Данные Гостя для формы брони: имя и email обязательны,
  // комментарий необязателен (глоссарий: «Бронь»).
  const [name, setName] = useState('')
  const [email, setEmail] = useState('')
  const [comment, setComment] = useState('')

  const windowRange = useMemo(() => bookingWindow(), [])

  useEffect(() => {
    let cancelled = false
    fetchMeetingTypes()
      .then((data) => {
        if (!cancelled) setMeetingTypes(data.meetingTypes)
      })
      .catch((e: unknown) => {
        if (!cancelled) {
          setError(e instanceof Error ? e.message : 'Не удалось загрузить типы встреч')
        }
      })
    return () => {
      cancelled = true
    }
  }, [])

  const loadSlots = useCallback(async (date: string, meetingTypeId: string) => {
    setLoading(true)
    try {
      const data = await fetchSlots(date, meetingTypeId)
      setSlots(data.slots)
      setOwnerTimeZone(data.timeZone)
    } catch (e) {
      setSlots(null)
      setError(e instanceof Error ? e.message : 'Не удалось загрузить слоты')
    } finally {
      setLoading(false)
    }
  }, [])

  const handleSelectType = (meetingType: MeetingType) => {
    setSelectedType(meetingType)
    setSelectedDate(null)
    setSelectedStart(null)
    setSlots(null)
    setOwnerTimeZone(null)
    setPhase('choose')
    setError(null)
  }

  const handleSelectDate = (date: string) => {
    if (!selectedType) return
    setSelectedDate(date)
    setSelectedStart(null)
    setPhase('choose')
    setError(null)
    void loadSlots(date, selectedType.id)
  }

  const handleSelectStart = (start: string) => {
    setSelectedStart(start)
    setPhase('form')
    setError(null)
  }

  const handleSubmit = async (event: FormEvent) => {
    event.preventDefault()
    if (!selectedDate || !selectedStart || !selectedType) return
    setSubmitting(true)
    setError(null)
    try {
      await createBooking({
        date: selectedDate,
        start: selectedStart,
        meetingTypeId: selectedType.id,
        name,
        email,
        comment,
      })
      setPhase('done')
      // Обновляем список: забронированный слот становится занятым.
      await loadSlots(selectedDate, selectedType.id)
    } catch (e) {
      if (e instanceof ApiError && e.status === 409) {
        setError('Этот слот уже заняли. Выберите другой.')
        setSelectedStart(null)
        setPhase('choose')
        await loadSlots(selectedDate, selectedType.id)
      } else {
        setError(e instanceof Error ? e.message : 'Не удалось создать бронь')
      }
    } finally {
      setSubmitting(false)
    }
  }

  if (phase === 'type') {
    return (
      <section>
        <h1>Запись на звонок</h1>
        <div className="card panel">
          <h2>Выберите тип встречи</h2>
          {error && <p className="error">{error}</p>}
          {!meetingTypes ? (
            <p className="hint">Загрузка…</p>
          ) : meetingTypes.length === 0 ? (
            <p className="hint">Пока нет типов встреч.</p>
          ) : (
            <ul className="meeting-types">
              {meetingTypes.map((t) => (
                <li key={t.id} className="card meeting-type">
                  <h3>{t.title}</h3>
                  <p>{t.description}</p>
                  <p className="hint">Длительность: {t.durationMinutes} мин</p>
                  <div className="actions">
                    <button
                      type="button"
                      className="button primary"
                      onClick={() => handleSelectType(t)}
                    >
                      Выбрать
                    </button>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </div>
      </section>
    )
  }

  return (
    <section>
      <h1>Запись на звонок</h1>
      <div className="booking-grid">
        <div className="card panel">
          {phase === 'done' && selectedType && selectedDate && selectedStart ? (
            <div className="phase">
              <h2>Бронь подтверждена. До встречи!</h2>
              <BookingSummary meetingType={selectedType} date={selectedDate} start={selectedStart} />
            </div>
          ) : phase === 'form' && selectedType && selectedDate && selectedStart ? (
            <div className="phase">
              <h2>Данные для брони</h2>
              <BookingSummary meetingType={selectedType} date={selectedDate} start={selectedStart} />
              <form className="owner-form" onSubmit={handleSubmit}>
                <div className="field">
                  <label htmlFor="booking-name">Имя</label>
                  <input
                    id="booking-name"
                    type="text"
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    required
                  />
                </div>
                <div className="field">
                  <label htmlFor="booking-email">Email</label>
                  <input
                    id="booking-email"
                    type="email"
                    value={email}
                    onChange={(e) => setEmail(e.target.value)}
                    required
                  />
                </div>
                <div className="field">
                  <label htmlFor="booking-comment">Комментарий</label>
                  <textarea
                    id="booking-comment"
                    value={comment}
                    onChange={(e) => setComment(e.target.value)}
                  />
                </div>
                {error && <p className="error">{error}</p>}
                <div className="actions">
                  <button
                    type="submit"
                    className="button primary"
                    disabled={submitting}
                  >
                    {submitting ? 'Брониров…' : 'Забронировать'}
                  </button>
                  <button
                    type="button"
                    className="button"
                    onClick={() => {
                      setSelectedStart(null)
                      setPhase('choose')
                    }}
                  >
                    Изменить
                  </button>
                </div>
              </form>
            </div>
          ) : (
            <div className="phase">
              <h2>Информация</h2>
              <dl className="summary">
                <div>
                  <dt>Тип встречи</dt>
                  <dd>{selectedType ? selectedType.title : 'Тип не выбран'}</dd>
                </div>
                <div>
                  <dt>Длительность</dt>
                  <dd>
                    {selectedType ? `${selectedType.durationMinutes} мин` : '—'}
                  </dd>
                </div>
                <div>
                  <dt>Выбранная дата</dt>
                  <dd>
                    {selectedDate
                      ? `${formatDate(selectedDate)}, ${weekdayName(selectedDate)}`
                      : 'Дата не выбрана'}
                  </dd>
                </div>
                <div>
                  <dt>Выбранное время</dt>
                  <dd>{selectedStart ? formatTime(selectedStart) : 'Время не выбрано'}</dd>
                </div>
              </dl>
              <p className="hint">
                Выберите дату в календаре, а затем свободный слот.
              </p>
              {selectedType && (
                <div className="actions">
                  <button type="button" className="button" onClick={() => setPhase('type')}>
                    Изменить тип
                  </button>
                </div>
              )}
            </div>
          )}
        </div>

        <div className="card panel">
          <h2>Календарь</h2>
          <Calendar
            selected={selectedDate}
            onSelect={handleSelectDate}
            minDate={windowRange.min}
            maxDate={windowRange.max}
          />
        </div>

        <div className="card panel">
          <h2>Статус слотов</h2>
          {phase !== 'form' && error && <p className="error">{error}</p>}
          <SlotList
            slots={slots}
            loading={loading}
            selected={selectedStart}
            onSelect={handleSelectStart}
          />
          <p className="hint">
            Время показано в вашем часовом поясе: {guestTimeZone()}.
            {ownerTimeZone ? ` Часовой пояс Владельца: ${ownerTimeZone}.` : ''}
          </p>
        </div>
      </div>
    </section>
  )
}
