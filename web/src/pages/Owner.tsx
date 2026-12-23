import { useState, type FormEvent } from 'react'
import { createMeetingType } from '../api'

export default function Owner() {
  const [id, setId] = useState('')
  const [title, setTitle] = useState('')
  const [description, setDescription] = useState('')
  const [duration, setDuration] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [success, setSuccess] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)

  const handleSubmit = async (event: FormEvent) => {
    event.preventDefault()
    setSubmitting(true)
    setSuccess(null)
    setError(null)
    try {
      await createMeetingType({
        id,
        title,
        description,
        durationMinutes: Number(duration),
      })
      setSuccess('Тип встречи создан')
      setId('')
      setTitle('')
      setDescription('')
      setDuration('')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Не удалось создать тип встречи')
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <section>
      <h1>Владелец</h1>
      <div className="card owner-card">
        <h2>Создание типа встречи</h2>
        <form className="owner-form" onSubmit={handleSubmit}>
          <div className="field">
            <label htmlFor="meeting-type-id">Id</label>
            <input
              id="meeting-type-id"
              type="text"
              value={id}
              onChange={(e) => setId(e.target.value)}
              required
            />
          </div>
          <div className="field">
            <label htmlFor="meeting-type-title">Название</label>
            <input
              id="meeting-type-title"
              type="text"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              required
            />
          </div>
          <div className="field">
            <label htmlFor="meeting-type-description">Описание</label>
            <textarea
              id="meeting-type-description"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
            />
          </div>
          <div className="field">
            <label htmlFor="meeting-type-duration">Длительность (мин)</label>
            <input
              id="meeting-type-duration"
              type="number"
              min="1"
              step="1"
              value={duration}
              onChange={(e) => setDuration(e.target.value)}
              required
            />
          </div>
          {error && <p className="error">{error}</p>}
          {success && <p className="success">{success}</p>}
          <div className="actions">
            <button type="submit" className="button primary" disabled={submitting}>
              {submitting ? 'Создаём…' : 'Создать'}
            </button>
          </div>
        </form>
      </div>
    </section>
  )
}
