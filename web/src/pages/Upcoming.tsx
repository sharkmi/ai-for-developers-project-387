import { useEffect, useState } from 'react'
import { fetchUpcoming, type UpcomingBooking } from '../api'
import { formatDateTime } from '../time'

// Подписи статусов броней — канонические термины глоссария: «предстоящая»
// (Upcoming) и «завершена» (Completed, присваивается автоматически
// прошедшим броням).
const STATUS_LABELS: Record<UpcomingBooking['status'], string> = {
  upcoming: 'Предстоящая',
  completed: 'Завершена',
}

export default function Upcoming() {
  const [bookings, setBookings] = useState<UpcomingBooking[] | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    let cancelled = false
    fetchUpcoming()
      .then((data) => {
        if (!cancelled) setBookings(data.bookings)
      })
      .catch((e: unknown) => {
        if (!cancelled) {
          setError(e instanceof Error ? e.message : 'Не удалось загрузить события')
        }
      })
    return () => {
      cancelled = true
    }
  }, [])

  if (error) return <p className="error">{error}</p>
  if (!bookings) return <p className="hint">Загрузка…</p>

  return (
    <section>
      <h1>Предстоящие события</h1>
      {bookings.length === 0 ? (
        <p className="hint">Пока нет записей на звонок.</p>
      ) : (
        <ul className="bookings">
          {bookings.map((b) => {
            // Комментарий Гостя — обычный текст; пустой и пробельный не
            // добавляет в карточку подпись и пустой блок.
            const comment = b.comment.trim()
            return (
              <li key={b.id} className="card booking">
                <p className="booking-type">{b.meetingType.title}</p>
                <p className="booking-status">{STATUS_LABELS[b.status]}</p>
                <p className="booking-name">{b.guestName}</p>
                <p className="booking-email">{b.guestEmail}</p>
                {comment && (
                  <div className="booking-comment">
                    <p className="booking-comment-label">Комментарий</p>
                    <p className="booking-comment-text">{comment}</p>
                  </div>
                )}
                <p>Слот: {formatDateTime(b.start)}</p>
                <p className="booking-created">Создано: {formatDateTime(b.createdAt)}</p>
              </li>
            )
          })}
        </ul>
      )}
    </section>
  )
}
