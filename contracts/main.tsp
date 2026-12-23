import "@typespec/http";

using TypeSpec.Http;

// Контракт API «Календаря звонков»: типы встреч, сетка слотов и запись на звонок.
// Тикет #21. Имена полей канонические по GLOSSARY.md (тикет #19): guestName,
// guestEmail, start. Моменты — RFC3339 в UTC (ADR 0001); конвертацию в пояс Гостя
// выполняет фронтенд, параметра «пояс Гостя» на сервере нет (исследование #3).

@service(#{title: "Календарь звонков API"})
namespace CallCalendar;

// --- Статусы ---

@doc("Состояние слота: свободен или занят бронью")
enum SlotStatus {
  available,
  taken,
}

@doc("Статус брони: вычисляется при чтении, не хранится (ADR 0005: отмены нет)")
enum BookingStatus {
  upcoming,
  completed,
}

// --- Базовые модели ---

@doc("Тип встречи: публичное описание звонка, созданный Владельцем")
model MeetingType {
  @doc("Идентификатор типа встречи (задаётся Владельцем, уникален); используется в публичной ссылке")
  id: string;
  @doc("Название звонка")
  title: string;
  @doc("Описание звонка")
  description: string;
  @doc("Длительность звонка в минутах; определяет размер слота")
  durationMinutes: int32;
}

@doc("Запрос на создание типа встречи (разделы Владельца, без входа)")
model MeetingTypeRequest {
  id: string;
  title: string;
  description: string;
  durationMinutes: int32;
}

@doc("Слот: момент начала и конец — RFC3339 в UTC; статус с учётом пересечений")
model Slot {
  @doc("Момент начала слота, RFC3339 в UTC")
  start: utcDateTime;
  @doc("Момент конца слота, RFC3339 в UTC")
  end: utcDateTime;
  status: SlotStatus;
}

@doc("Бронь: запись Гостя на слот выбранного типа встречи")
model Booking {
  id: int64;
  @doc("Идентификатор типа встречи, на который оформлена бронь")
  meetingTypeId: string;
  @doc("Имя Гостя")
  guestName: string;
  @doc("Email Гостя")
  guestEmail: string;
  @doc("Комментарий Гостя (необязательный)")
  comment: string;
  @doc("Момент начала брони, RFC3339 в UTC")
  start: utcDateTime;
  @doc("Момент создания брони, RFC3339")
  createdAt: utcDateTime;
}

@doc("Запрос на бронирование: день Владельца из окна записи, момент начала слота, тип встречи, обязательные имя и email Гостя, необязательный комментарий")
model BookingRequest {
  @doc("День Владельца (YYYY-MM-DD) из окна записи [сегодня, сегодня + 13]")
  date: plainDate;
  @doc("Момент начала слота, RFC3339")
  start: utcDateTime;
  meetingTypeId: string;
  @doc("Имя Гостя (обязательное)")
  name: string;
  @doc("Email Гостя (обязательный)")
  email: string;
  @doc("Комментарий Гостя (необязательный)")
  comment?: string;
}

@doc("Бронь из списка Владельца: дополнена Типом встречи и статусом, вычисляемыми при чтении")
model OwnerBooking {
  ...Booking;
  meetingType: MeetingType;
  status: BookingStatus;
}

@doc("Ошибка: тело ответа об ошибке (400/409/500)")
model ErrorResponse {
  @doc("Сообщение об ошибке на русском языке")
  error: string;
}

// --- Конверты ответов ---

model MeetingTypeListResponse {
  meetingTypes: MeetingType[];
}

model MeetingTypeResponse {
  @statusCode _: 201;
  meetingType: MeetingType;
}

@doc("Сетка слотов дня и часовой пояс Владельца, в котором заданы рабочие часы")
model SlotsResponse {
  slots: Slot[];
  @doc("IANA-пояс Владельца (рабочие часы заданы в нём)")
  timeZone: string;
}

model BookingResponse {
  @statusCode _: 201;
  booking: Booking;
}

model UpcomingBookingsResponse {
  @doc("Предстоящие брони всех типов в одном списке, отсортированном по моменту начала")
  bookings: OwnerBooking[];
}

// --- Эндпоинты ---

@route("/api/meeting-types")
interface MeetingTypes {
  @doc("Публичный список типов встреч: название, описание, длительность")
  @get
  list(): MeetingTypeListResponse | ErrorResponse;

  @doc("Создание типа встречи (разделы Владельца, без входа)")
  @post
  create(@body body: MeetingTypeRequest): MeetingTypeResponse | ErrorResponse;
}

@route("/api/slots")
interface Slots {
  @doc("Сетка слотов дня Владельца для типа встречи: рабочие часы 09:00–18:00, шаг стартов 30 минут, длительность слота — у типа; статусы с учётом пересечений. День — из окна записи [сегодня, сегодня + 13]")
  @get
  grid(@query date: plainDate, @query id: string): SlotsResponse | ErrorResponse;
}

@route("/api/bookings")
interface Bookings {
  @doc("Бронирование слота: имя и email обязательны, комментарий необязателен; пересечение времени с существующей бронью — 409")
  @post
  create(@body body: BookingRequest): BookingResponse | ErrorResponse;
}

@route("/api/bookings/upcoming")
interface UpcomingBookings {
  @doc("Предстоящие брони всех типов в одном списке; статус вычисляется при чтении")
  @get
  list(): UpcomingBookingsResponse | ErrorResponse;
}