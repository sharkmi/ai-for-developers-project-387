import createClient from 'openapi-fetch'
import type { components, paths } from './api/schema'

// Типы домена — из сгенерированного контракта (schema.d.ts), а не ручные
// интерфейсы. Источник истины — contracts/main.tsp: schema.d.ts генерируется
// из OpenAPI командой `npm run generate` в contracts/. Расхождение фронтенда
// с контрактом ловится компилятором.

export type MeetingType = components['schemas']['MeetingType']
export type Slot = components['schemas']['Slot']
export type Booking = components['schemas']['Booking']
// UpcomingBooking — бронь из списка Владельца: дополнена Типом встречи
// и статусом, вычисляемыми при чтении (OwnerBooking в контракте).
export type UpcomingBooking = components['schemas']['OwnerBooking']
// Статус брони (канонический термин глоссария): вычисляется при чтении,
// на сервере не хранится (ADR 0005: отмены нет, истории нет).
export type BookingStatus = components['schemas']['BookingStatus']

export class ApiError extends Error {
  status: number

  constructor(message: string, status: number) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

// Клиент строится по типам контракта: пути, query-параметры и тела проверяются
// компилятором. baseUrl — текущий origin (приложение и API однопроисходящие;
// в dev vite проксирует /api на сервер). Обёртка fetch динамически берёт
// globalThis.fetch, чтобы тесты подменяли его через vi.stubGlobal.
const client = createClient<paths>({
  baseUrl: window.location.origin,
  // openapi-fetch передаёт готовый Request (метод/заголовки/тело внутри),
  // а ссылку на globalThis.fetch берём в момент вызова — так тесты
  // подменяют fetch через vi.stubGlobal.
  fetch: (request: Request) => globalThis.fetch(request),
})

// Сообщение об ошибке: из тела ErrorResponse, иначе — сообщение по умолчанию
// (например, когда тело ответа не JSON).
function errorMessage(error: unknown, status: number): string {
  if (error && typeof error === 'object' && 'error' in error) {
    const message = (error as { error: unknown }).error
    if (typeof message === 'string' && message) return message
  }
  return `Ошибка запроса: ${status}`
}

// fetchSlots запрашивает сетку слотов дня Владельца для типа встречи
// (длительность слота задаёт тип) и часовой пояс Владельца.
export async function fetchSlots(
  date: string,
  meetingTypeId: string,
): Promise<components['schemas']['SlotsResponse']> {
  const { data, error, response } = await client.GET('/api/slots', {
    params: { query: { date, id: meetingTypeId } },
  })
  if (!response.ok) throw new ApiError(errorMessage(error, response.status), response.status)
  return data as components['schemas']['SlotsResponse']
}

// createBooking бронирует слот: день Владельца, момент начала RFC3339,
// тип встречи, обязательные имя и email Гостя, необязательный комментарий.
export async function createBooking(
  body: components['schemas']['BookingRequest'],
): Promise<components['schemas']['BookingResponse']> {
  const { data, error, response } = await client.POST('/api/bookings', { body })
  if (!response.ok) throw new ApiError(errorMessage(error, response.status), response.status)
  return data as components['schemas']['BookingResponse']
}

// fetchUpcoming запрашивает список предстоящих броней Владельца: все типы
// в одном списке, отсортированном по моменту начала; статус каждой брони
// вычисляется сервером при чтении.
export async function fetchUpcoming(): Promise<components['schemas']['UpcomingBookingsResponse']> {
  const { data, error, response } = await client.GET('/api/bookings/upcoming')
  if (!response.ok) throw new ApiError(errorMessage(error, response.status), response.status)
  return data as components['schemas']['UpcomingBookingsResponse']
}

export async function fetchMeetingTypes(): Promise<components['schemas']['MeetingTypeListResponse']> {
  const { data, error, response } = await client.GET('/api/meeting-types')
  if (!response.ok) throw new ApiError(errorMessage(error, response.status), response.status)
  return data as components['schemas']['MeetingTypeListResponse']
}

export async function createMeetingType(
  body: components['schemas']['MeetingTypeRequest'],
): Promise<components['schemas']['MeetingTypeResponse']> {
  const { data, error, response } = await client.POST('/api/meeting-types', { body })
  if (!response.ok) throw new ApiError(errorMessage(error, response.status), response.status)
  return data as components['schemas']['MeetingTypeResponse']
}