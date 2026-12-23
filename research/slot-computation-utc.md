# Вычисление слотов в UTC-модели (DST, границы дня, конвертация для Гостя)

Исследование по тикету [#3](https://github.com/sharkmi/ai-for-developers-project-386/issues/3)
wayfinder-карты [#2](https://github.com/sharkmi/ai-for-developers-project-386/issues/2).
Дата: 2026-12-20. Статус: выводы для будущих тикетов-слайсов реализации, само исследование код не меняет.

Вопросы: (1) как хранить Доступность, чтобы DST не сдвигал локальные часы записи;
(2) как выводить Окно доступности дня из пояса Владельца в UTC; (3) где проходит край
системы для Гостя; (4) подводные камни `time.LoadLocation`/`time.Date` и практики
первоисточников (Go time, IANA tz, модель Cal.com).

## Краткие выводы

1. Доступность хранить как **настенные часы** (день недели + `HH:MM` начала/конца)
   в привязке к IANA-имени часового пояса Владелца — никогда как UTC-инстанты.
   Так делает Cal.com (`Availability.startTime/endTime` типа TIME + `Schedule.timeZone`).
2. «День» всегда определяется в поясе Владелца: границы дня — `time.Date(...,0,0,0,0,loc)`
   и `time.Date(...,дата+1,0,0,0,0,loc)`; в UTC это 23/24/25 часов. Окно доступности —
   полуоткрытый интервал `[start, end)` в настенном времени владельца, в UTC выдаётся
   через `.UTC()`.
3. Слоты считать в настенном времени владельца: старты `windowStart + k·шаг`, пока
   `start + Длительность ≤ windowEnd`; каждый старт конвертировать в UTC-инстант.
   DST сдвигает только UTC-отображение, не локальную сетку.
4. Край системы для Гостя: **API говорит только RFC3339 в UTC, конвертацию в пояс
   Гостя делает фронтенд** (`Intl.DateTimeFormat`, по умолчанию — пояс браузера).
   Параметр «пояс Гостя» на сервер не вводить; понадобится только для серверного
   рендера вроде email (тогда — явный IANA-параметр с валидацией `LoadLocation`).
5. Главные ловушки Go: `Parse` без зоны молча даёт UTC; неизвестная аббревиатура зоны
   фабрикует нулевое смещение; `Date` при DST-переходе возвращает «корректное время
   в одной из двух зон, не гарантируя какой»; `==` сравнивает не только инстант;
   `Truncate` работает в абсолютном времени; `Add(24h)` ≠ `AddDate(0,0,1)`;
   в контейнере без `/usr/share/zoneinfo` нужен импорт `time/tzdata`.

## 1. Основа: два рода времени

В базе tz время двух родов, и путать их — источник всех DST-ошибок:

- **Инстант** (момент, POSIX-метка) — однозначен. База tz «разбивает мир на зоны,
  часы которых согласны о метках после POSIX-эпохи (1970-01-01 00:00:00 UTC)»
  ([IANA, theory.html](https://data.iana.org/time-zones/theory.html)). Конвертация
  инстанта в настенные часы любой зоны — однозначна.
- **Настенные часы** (календарная дата + время суток) — в зоне с DST могут быть
  неоднозначными (складка: час повторился) или несуществующими (провал: час пропал).
  Документация Go это фиксирует дословно: «A daylight savings time transition skips
  or repeats times. For example, in the United States, March 13, 2011 2:15am never
  occurred, while November 6, 2011 1:15am occurred twice. In such cases, the choice
  of time zone, and therefore the time, is not well-defined. Date returns a time that
  is correct in one of the two zones involved in the transition, but it does not
  guarantee which.» ([time.Date](https://pkg.go.dev/time#Date); цитата сверена с
  исходником `src/time/time.go` Go 1.27.5).

Правило для проекта (вытекает из ADR 0001): **Брони и Слоты — инстанты (UTC,
RFC3339); Доступность — настенные часы (день недели + время суток) + имя IANA-зоны
Владелца**. Инстант — то, что нельзя назначить на «каждый понедельник»: у «09:00 по
Берлину» два разных UTC-инстанта в году (летом 07:00Z, зимой 08:00Z), поэтому
еженедельное правило в UTC закодировать невозможно без дрейфа локальных часов.

## 2. Хранение Доступности

### Рекомендуемая схема

Еженедельные часы — запись `(день_недели, start "HH:MM", end "HH:MM")`, смысл —
«настенное время в Часовом поясе владельца». Плюс отдельно: Часовой пояс владельца
(TEXT с IANA-именем, валидируется `time.LoadLocation` при сохранении), блокировки и
точечные переопределения дат — календарная дата `YYYY-MM-DD` (день в поясе владельца,
см. глоссарий: «Окно доступности … выведенный из Доступности по приоритету»).

Числа дней недели: у Cal.com и JS `0 = Вс` ([`Date.getDay()`](https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Global_Objects/Date/getDay)),
у Go `time.Weekday` тоже `0 = Вс` — это совпадающее соглашение обоих наших рантаймов;
ISO 8601 предписывает `1 = Пн … 7 = Вс`. Исследование не решает, но рекомендует
зафиксировать в спецификации API одно соглашение для всех трёх краёв (хранилище,
бэкенд, фронтенд) — дешевле всего `0 = Вс` (нет перекодировки JS↔Go).

### Почему не UTC-инстанты

Правило «Пн 09:00–18:00» в поясе `Europe/Berlin` даёт разные инстанты в зависимости
от сезона: 2026-03-29 (день весеннего перехода) окно 09:00–18:00 локально — это
07:00–16:00 UTC, а 2026-10-25 (осенний переход) — 08:00–17:00 UTC (проверено
программой-зондом, см. §7). Хранение инстантом «среднего» окна сдвинуло бы локальные
часы записи на час полгода — ровно та неоднозначность, ради которой ADR 0001
отверг наивную модель.

### Прецедент Cal.com

В первоисточнике (схема Prisma репозитория `calcom/cal.com`, закреплённый снимок
`ae027bb`): еженедельная доступность — **время суток без даты**, а не инстант:

```prisma
model Availability {
  days        Int[]           // дни недели
  startTime   DateTime   @db.Time   // настенное время суток
  endTime     DateTime   @db.Time
  date        DateTime?  @db.Date   // переопределение конкретной даты
  scheduleId  Int
  // ...
}
model Schedule {
  name        String
  timeZone    String?     // IANA-имя зоны
  availability Availability[]
}
```

([packages/prisma/schema.prisma](https://github.com/calcom/cal.com/blob/ae027bb70e694e2d2c44569f398d6cbcee0389b1/packages/prisma/schema.prisma)).
Postgres-тип `TIME` — именно «часы-минуты» без зоны и даты: та же модель
«настенные часы + имя зоны рядом», что рекомендуем мы. В SQLite (наш случай)
это TEXT `'HH:MM'` с CHECK-констрейнтом формата.

## 3. Окно доступности дня и сетка слотов в UTC

### Границы дня

«День» — календарная дата **в поясе Владельца**. Границы:

```go
dayStart := time.Date(y, m, d, 0, 0, 0, 0, ownerLoc)      // 00:00 локально
dayEnd   := time.Date(y, m, d+1, 0, 0, 0, 0, ownerLoc)     // 00:00 следующего дня
```

Длительность `dayEnd.Sub(dayStart)` не всегда 24ч: зонд на Europe/Berlin 2026 года
даёт 23ч0м0с (2026-03-29), 24ч (обычный день), 25ч0м0с (2026-10-25). Поэтому
суточные сдвиги (`Add(24h)`) для календарной арифметики запрещены — только `Date`/
`AddDate` (см. §5).

### Окно и полуоткрытый интервал

```go
winStart := time.Date(y, m, d, startH, startM, 0, 0, ownerLoc)
winEnd   := time.Date(y, m, d, endH, endM, 0, 0, ownerLoc)
```

Окно — полуоткрытый `[winStart, winEnd)`: время окончания «не входит», последний
Слот должен целиком уложиться: `slotStart.Add(duration).Compare(winEnd) <= 0`.
Полуоткрытый интервал устраняет класс ошибок «слот 17:30–18:00 и окно до 18:00» —
граница принадлежит ровно одной стороне. Для API и БД инстанты выдаются/хранятся
в UTC: `winStart.UTC()`, `winEnd.UTC()` — формат RFC3339 с `Z`.

### DST-переходы внутри окна

Переходы почти всегда ночью (01:00–03:00), окна доступности дневные, поэтому
столкновение редко. Но политика нужна, потому что Go не гарантирует выбор зоны
(цитата §1). Эмпирика зонда (Go 1.27.5):

| Ситуация | Запрос | Результат `time.Date` |
|---|---|---|
| Провал (весна, NY 2026-03-08: часы 02:00→03:00) | 02:30 | **01:30** (сдвиг назад на величину провала, зона до перехода) |
| Складка (осень, NY 2026-11-01: 02:00→01:00) | 01:30 | **первый** экземпляр (зона до перехода, EDT); второй — `t.Add(1h)` |

`time.ParseInLocation` ведёт себя так же. Практический вывод: строить окна только
через `time.Date` с локацией владельца и принимать его нормализацию; если бизнесу
критичен точный выбор в переход (не наш случай), детектить вручную round-trip'ом
(`t.In(loc).Hour() != запрошенный` ⇒ время в провале/складке).

### Сетка стартов и роль шага

Независимо от того, равен ли шаг Длительности Типа встречи или шаг общий для всех
типов (выбор вне этого исследования), старты считаются одинаково — **в настенном
времени владельца**, шагом от начала окна:

```go
for s := winStart; s.Add(duration).Compare(winEnd) <= 0; s = s.Add(step) {
    slots = append(slots, Slot{Start: s.UTC(), End: s.Add(duration).UTC()})
}
```

Зонд: Берлин 2026-03-29, окно 09:00–18:00, шаг 30 мин, длительность 30 мин →
18 стартов 09:00…17:30, локальная сетка идентична любому другому дню, меняется
только UTC-отображение (07:00Z…15:30Z). Шаг 20 мин при длительности 45 мин даёт
стыкующиеся старты 09:00, 09:20, 09:40… с последним стартом 17:00 (17:45 ≤ 18:00) —
условие «целиком в окне» корректно отсекает хвост. DST не «ломает» сетку, потому что
арифметика ведётся в настенных часах владельца, а переход внутри дневного окна
практически исключён.

## 4. Край системы для Гостя

**Решение: API — только UTC (RFC3339); конвертация в Часовой пояс гостя —
на фронтенде.** Пояс гостя сервер не принимает.

Обоснование:

- `Date` в JS — тоже инстант (мс с эпохи); браузер — единственный авторитетный
  источник пояса устройства. `Intl.DateTimeFormat` по умолчанию использует
  «time zone рантайма» и принимает любое IANA-имя параметром `timeZone`
  ([MDN](https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Global_Objects/Intl/DateTimeFormat/DateTimeFormat)):
  `new Intl.DateTimeFormat("ru-RU", {hour: "2-digit", minute: "2-digit"}).format(new Date(iso))`.
- Определять пояс гостя на сервере (IP, заголовки) ненадёжно; принимать с клиента
  и доверять без валидации — дыра. ADR 0001 говорит «конвертация на краях системы»:
  серверный край — пояс Владельца (он задан в данных), клиентский край — пояс Гостя
  (он дан браузером).
- Проекция на API: `GET /api/slots?date=YYYY-MM-DD` трактует дату как день
  **Владельца** и возвращает слоты инстантами `{"start":"2026-03-29T07:00:00Z",…}`;
  текущий формат `"HH:MM"` без зоны (internal/domain/slot.go) — устаревает.
  Фронтенд группирует инстанты по местным суткам Гостя и подписывает зону
  (как Cal.com показывает «Times in Europe/Berlin» на странице записи).

Нюанс «дня Гостя»: местные сутки гостя могут пересекать два дня владельца
(смена зоны ±N часов). Два варианта: (A) страница слотов — по дате владельца с
подписью его зоны — рекомендация для MVP; (B) гостевой день агрегирует хвосты двух
дат владельца — точнее, но сложнее в UI и API. Выбор — за тикетом спецификации.

Когда серверу всё же нужен пояс гостя: серверный рендер контента для гостя
(email-напоминания вне скоупа). Тогда — отдельный явный параметр `timeZone` с
IANA-именем, валидация через `time.LoadLocation` (невалидное имя → 400), дефолт UTC.
До такого тикета не вводить.

## 5. Подводные камни Go time (проверено зондом на Go 1.27.5)

1. **`Parse` без зоны → UTC.** «In the absence of a time zone indicator, Parse
   returns a time in UTC» ([time.Parse](https://pkg.go.dev/time#Parse)).
   Зонд: `Parse("2026-03-27 12:00")` → `12:00 UTC`. Для настенного времени
   владельца — только `ParseInLocation(layout, value, ownerLoc)` (он трактует строку
   в заданной локации).
2. **Аббревиатуры зон фабрикуют нулевое смещение.** «If the zone abbreviation is
   unknown, Parse records the time as being in a fabricated location with the given
   zone abbreviation and a zero offset… To avoid such problems, prefer time layouts
   that use a numeric zone offset, or use ParseInLocation» (там же). Зонд:
   `Parse("… 12:00 XYZ")` → `12:00 XYZ (UTC+00:00)` — молча неверный инстант.
3. **`Date` нормализует выход за диапазон и паникует на nil-локации.** «October 32
   converts to November 1», «Date panics if loc is nil» ([time.Date](https://pkg.go.dev/time#Date)).
   Валидация «часы ≤ 23, минуты ≤ 59» до вызова — на стороне домена.
4. **DST не определён — не закладываться на выбор** (цитата §1). Не использовать
   настенное время в переход как устойчивый идентификатор.
5. **`==` сравнивает не только инстант.** «Two times can be equal even if they are
   in different locations… most code should use Equal instead»
   ([Time.Equal](https://pkg.go.dev/time#Equal)). Зонд: `a == a.UTC()` → `false`,
   `a.Equal(a.UTC())` → `true`. Все сравнения инстантов — `Equal`/`Compare`.
6. **`Truncate`/`Round` — абсолютное время.** «Truncate operates on the time as an
   absolute duration since the zero time; it does not operate on the presentation
   form… Truncate(Hour) may return a time with a non-zero minute, depending on the
   time's Location» ([Time.Truncate](https://pkg.go.dev/time#Truncate)). Зонд:
   12:30 в Asia/Kolkata (+05:30) после `Truncate(Hour)` остаётся 12:30.
   Для выравнивания слотов к сетке не использовать — только арифметика в поясе.
7. **`Add(24h)` ≠ `AddDate(0,0,1)`.** «Dates are fundamentally coupled to timezones,
   and calendrical periods like days don't have fixed durations»
   ([Time.AddDate](https://pkg.go.dev/time#AddDate)). Зонд (NY, через весенний
   переход): `AddDate(0,0,1)` от 12:00 → 12:00 (та же стенка), `Add(24h)` → 13:00.
8. **`LoadLocation` и контейнеры.** Имя — IANA-вид `Area/City`; `""`/`"UTC"` → UTC,
   `"Local"` → локаль машины; путь поиска: переменная `ZONEINFO` → системная база
   (`/usr/share/zoneinfo`) → `$GOROOT/lib/time/zoneinfo.zip` → пакет `time/tzdata`,
   если импортирован ([time.LoadLocation](https://pkg.go.dev/time#LoadLocation)).
   Минимальные образы (scratch/distroless) базу не содержат: импортировать `_ "time/tzdata"`
   в `main` (+450 КБ к бинарю) или собирать с `-tags timetzdata`
   ([time/tzdata](https://pkg.go.dev/time/tzdata)). Зонд: неизвестное имя и `..` в
   имени — ошибка (не паника) — можно валидировать пользовательский ввод.
9. **Сервер не должен опираться на `time.Local`.** Текущий `SlotDateTime`
   (internal/domain/slot.go:96) парсит слот в `time.Local` — при реализации
   заменить на пояс Владелца из хранилища; `time.Local` допустим лишь как дефолт
   разработки, не как источник истины.
10. **Уникальность и «прошлость» — в UTC.** Броня хранит инстант начала в UTC:
    `UNIQUE` в БД и `IsPast` сравнивают инстанты, поэтому двойная бронь одного и
    того же момента из разных зон корректно коллидирует, а прошлое определяется
    единообразно. Смешение зон в одной колонке (local+UTC) исключить.

## 6. Чек-лист для тикетов-слайсов реализации

- [ ] Таблицы доступности: `weekday INT`, `start_min INT`/`end_min INT` (или TEXT
      `HH:MM` + CHECK), зона владельца TEXT с валидацией `LoadLocation`; дата
      блокировок/переопределений — `YYYY-MM-DD` (день владельца).
- [ ] Домен: `WindowForDay(date, ownerLoc)` → `[winStart, winEnd)` через `time.Date`;
      границы дня — полуоткрытые; конвертация в UTC только на выходе из домена.
- [ ] `GenerateSlots(winStart, winEnd, step, duration)` — старты в настенном времени
      владельца, условие `start+duration ≤ winEnd`, выдача UTC-инстантов.
- [ ] API: слоты и брони — RFC3339 UTC; `?date=` — день владельца; убрать `HH:MM`
      без зоны; подпись зоны владельца в ответе страницы слотов.
- [ ] Фронтенд: форматирование `Intl.DateTimeFormat` (пояс браузера), отображение
      дня владельца с подписью зоны; группировка инстантов по местным суткам гостя.
- [ ] Бэкенд: импорт `_ "time/tzdata"` в `cmd/server`; запрет `time.Local`
      и `Parse` без локации в домене; сравнения через `Equal`/`Compare`.
- [ ] Тесты: зондовые случаи — Берлин 2026-03-29 (23ч день), 2026-10-25 (25ч),
      NY gap/fold; фиксированный `now` уже есть в `Server.now`.

## 7. Методология и источники

Первоисточники, проверенные напрямую 2026-12-20:

- [pkg.go.dev/time](https://pkg.go.dev/time): `Date`, `Parse`, `ParseInLocation`,
  `Time.Equal`, `Time.Truncate`, `Time.AddDate`, `LoadLocation` — цитаты сверены с
  исходниками дистрибутива Go 1.27.5 (`$GOROOT/src/time/time.go`, `format.go`,
  `zoneinfo.go`, `tzdata/tzdata.go`), текст документации совпадает.
- [pkg.go.dev/time/tzdata](https://pkg.go.dev/time/tzdata) — встраиваемая база tz.
- [IANA Time Zone Database, theory.html](https://data.iana.org/time-zones/theory.html) —
  модель «зоны согласны о метках UTC; история гражданского времени».
- [calcom/cal.com, packages/prisma/schema.prisma](https://github.com/calcom/cal.com/blob/ae027bb70e694e2d2c44569f398d6cbcee0389b1/packages/prisma/schema.prisma)
  (закреплённый снимок `ae027bb`) — модели `Availability`/`Schedule`.
- [MDN: Intl.DateTimeFormat() constructor](https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Global_Objects/Intl/DateTimeFormat/DateTimeFormat) —
  параметр `timeZone`, дефолт — пояс рантайма.
- Эмпирика: программа-зонд на Go 1.27.5 (`time.LoadLocation`, `time.Date`,
  `Parse`/`ParseInLocation`, `Truncate`, `Add`/`AddDate`, длина календарного дня,
  сетки слотов в Europe/Berlin и America/New_York за 2026). Ключевые результаты
  приведены в §3 и §5 inline; зонд воспроизводим — все значения получены кодом,
  а не переписаны из чужих статей.
