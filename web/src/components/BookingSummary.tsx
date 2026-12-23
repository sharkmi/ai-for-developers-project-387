import type { MeetingType } from '../api'
import { formatDate, formatTime, weekdayName } from '../time'

interface Props {
  meetingType: MeetingType
  date: string
  start: string
}

// BookingSummary — сводка выбранной брони: Тип встречи, дата, время
// и длительность. Общая для формы брони и экрана подтверждения.
export default function BookingSummary({ meetingType, date, start }: Props) {
  return (
    <dl className="summary">
      <div>
        <dt>Тип встречи</dt>
        <dd>{meetingType.title}</dd>
      </div>
      <div>
        <dt>Выбранная дата</dt>
        <dd>
          {formatDate(date)},<br />
          {weekdayName(date)}
        </dd>
      </div>
      <div>
        <dt>Выбранное время</dt>
        <dd>{formatTime(start)}</dd>
      </div>
      <div>
        <dt>Длительность</dt>
        <dd>{meetingType.durationMinutes} мин</dd>
      </div>
    </dl>
  )
}