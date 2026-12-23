# Календарь звонков (продолжение)

[![hexlet-check](https://github.com/sharkmi/ai-for-developers-project-387/actions/workflows/hexlet-check.yml/badge.svg)](https://github.com/sharkmi/ai-for-developers-project-387/actions)

Второй учебный проект курса «ИИ для разработчиков»: поверх готового сервиса
бронирования «Календарь звонков» настраивается работа ИИ-агентов в GitHub —
разбор обращений в issues, реализация по спецификациям, pull requests с
независимым ревью агентом и регулярные проверки по расписанию. Решения
остаются за человеком.

Учебный проект Хекслета: https://ru.hexlet.io/programs/ai-for-developers
Как это должно работать: https://files.hexlet.app/a/2ipc5m

## Приложение

Сервис бронирования времени по мотивам [Cal.com](https://cal.com): владелец
публикует доступное время, гость выбирает свободный слот и записывается на
звонок без регистрации.

**Рабочий адрес приложения (из предыдущего проекта):
https://ai-for-developers-project-386-cpkx.onrender.com**

> Развёрнуто на бесплатном тарифе Render из репозитория первого проекта;
> после 15 минут без запросов сервис засыпает, первый запрос отвечает дольше
> обычного. База в памяти: данные сбрасываются после перезапуска.

Исходный проект «Календарь звонков»:
https://github.com/sharkmi/ai-for-developers-project-386 — там же исходная
спецификация (`docs/spec.md`), задания (`docs/assignment.md`) и архитектурные
решения (`docs/adr/`), перенесённые в этот репозиторий.

## Стек

- **Бэкенд:** Go (стандартный `net/http`), SQLite через `modernc.org/sqlite`
  (чистый Go, без CGO)
- **Фронтенд:** React 19 + Vite + TypeScript; сборка встраивается в бинарник
  через `go:embed`
- **Контракт API:** TypeSpec (`contracts/main.tsp`), клиентский SDK генерируется
  из контракта
- **Тесты:** `testing` + `httptest` (Go), `vitest` + Testing Library (React),
  Playwright (e2e); линтеры — `golangci-lint`, `oxlint`, `typos`, `betterleaks`
- **Автоматизация:** GitHub Actions (гейты качества, release-please), скиллы
  Мэтта Покока в `.agents/skills/`, инструкции агентов — `AGENTS.md` и
  `docs/agents/`

## Установка

Требования: Go 1.27+, Node.js 26+ (версии закреплены в `mise.toml`), `make`;
для запуска через Docker — Docker и docker compose.

```bash
git clone https://github.com/sharkmi/ai-for-developers-project-387.git
cd ai-for-developers-project-387
make build   # установлены зависимости фронтенда и собран бинарник
```

## Использование

### Сервер

```bash
make build   # собрать фронтенд и бинарник сервера (bin/server)
make run     # запустить сервер на http://localhost:8080 (база bookings.db)
```

Прямой запуск без сборки:

```bash
go run ./cmd/server           # база bookings.db в текущем каталоге
./bin/server -db :memory:     # база в памяти
./bin/server -addr :9090      # другой порт
```

### Фронтенд в режиме разработки

```bash
make web-dev   # vite dev-server на :5173, запросы /api проксируются на :8080
```

### Docker

```bash
make docker-build   # собрать образ
make docker-up      # запустить сервис (сервер на :8080, база в памяти)
make docker-down    # остановить сервис и удалить контейнеры
```

### Проверки

```bash
make check   # все гейты качества (то же, что запускает CI)
make test    # go test ./...
make lint    # gofmt + oxlint
```

Инструкции для агентов и настройки скиллов — в `AGENTS.md`, `docs/agents/`
и `.agents/skills/`.

---

<details>
<summary>Автоматические тесты Хекслета</summary>

Тесты запускаются на каждый коммит. За запуск отвечает файл `.github/workflows/hexlet-check.yml` — не удаляйте и не переименовывайте ни его, ни репозиторий.

</details>

## О Хекслете

[Хекслет](https://ru.hexlet.io/) — школа программирования: авторские программы обучения с практикой, поддержкой наставников и реальными проектами, которые остаются в резюме. Этот репозиторий — один из таких проектов.