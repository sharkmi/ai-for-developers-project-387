import { useEffect, useState } from 'react'
import { fetchMeetingTypes, type MeetingType } from '../api'

export default function MeetingTypes() {
  const [types, setTypes] = useState<MeetingType[] | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    let cancelled = false
    fetchMeetingTypes()
      .then((data) => {
        if (!cancelled) setTypes(data.meetingTypes)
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

  if (error) return <p className="error">{error}</p>
  if (!types) return <p className="hint">Загрузка…</p>

  return (
    <section>
      <h1>Типы встреч</h1>
      {types.length === 0 ? (
        <p className="hint">Пока нет типов встреч.</p>
      ) : (
        <ul className="meeting-types">
          {types.map((t) => (
            <li key={t.id} className="card meeting-type">
              <h2>{t.title}</h2>
              <p>{t.description}</p>
              <p className="hint">Длительность: {t.durationMinutes} мин</p>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}
