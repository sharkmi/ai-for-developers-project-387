// Форматирование дат и моментов времени.
// Пояс Гостя — пояс браузера (Intl по умолчанию); параметра «пояс Гостя»
// на сервере нет, конвертация выполняется на фронте (исследование #3).

const MONTHS = [
  'января',
  'февраля',
  'марта',
  'апреля',
  'мая',
  'июня',
  'июля',
  'августа',
  'сентября',
  'октября',
  'ноября',
  'декабря',
]

// formatDate — дата без времени: «28 марта 2026 г.». Аргумент — ключ дня
// YYYY-MM-DD (день Владельца из календаря и окна записи).
export function formatDate(date: string): string {
  const [year, month, day] = date.split('-').map(Number)
  if (!year || !month || !day) return date
  return `${day} ${MONTHS[month - 1]} ${year} г.`
}

// weekdayName — название дня недели даты YYYY-MM-DD на русском.
export function weekdayName(date: string): string {
  const weekday = new Date(`${date}T00:00:00`).getDay()
  const names = ['воскресенье', 'понедельник', 'вторник', 'среда', 'четверг', 'пятница', 'суббота']
  return names[weekday]
}

// formatTime — время момента в часовом поясе Гостя: «09:30».
export function formatTime(iso: string): string {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return iso
  return date.toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' })
}

// formatDateTime — дата и время момента в часовом поясе Гостя:
// «28 марта 2026, 09:30».
export function formatDateTime(iso: string): string {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return iso
  const day = date.getDate()
  const month = MONTHS[date.getMonth()]
  const year = date.getFullYear()
  const time = date.toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' })
  return `${day} ${month} ${year}, ${time}`
}

// isPast — момент уже прошёл относительно «сейчас»: момент, равный «сейчас»,
// не считается прошедшим (совпадает с серверным IsPast). Порог — текущий
// момент Гостя (пояс браузера). Сервер остаётся авторитетным: он отклоняет
// бронь прошедшего слота (400, domain.ErrPastSlot); проверка в UI — только
// удобство, чтобы прошедшие слоты показывались недоступными (спека #12,
// история 11).
export function isPast(iso: string): boolean {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return false
  return date.getTime() < Date.now()
}

// guestTimeZone — IANA-имя часового пояса Гостя (пояса браузера).
export function guestTimeZone(): string {
  return Intl.DateTimeFormat().resolvedOptions().timeZone
}
