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

## Агент в GitHub

Воркфлоу `.github/workflows/opencode.yml` подключает к репозиторию агента
OpenCode: он запускается в GitHub Actions и отвечает на команды в комментариях
к issue и pull request.

- **События:** `issue_comment` и `pull_request_review_comment`,
  `types: [created]` (правка комментария не вызывает повторный запуск).
- **Команды вызова:** `/oc` и `/opencode` в тексте комментария — набор команд
  задаётся условием `if` воркфлоу.
- **Кто может вызывать:** только доверенные участники (список логинов
  `sharkmi`); комментарии ботов, включая собственные сообщения агента,
  игнорируются.
- **Модель:** `opencode/deepseek-v4.1-flash` (OpenCode CLI 2.5.1, версия
  закреплена; ключ лежит в секрете `OPENCODE_API_KEY`).
- **Назначение:** агент читает задачу из комментария, использует скиллы проекта
  (`to-spec`, `to-tickets`, `implement-spec`, `pr`, `code-review`, …),
  публикует ответы комментариями и может готовить изменения кода pull request.
  Вопросы запрещены (на раннере некому ответить); решения принимает человек.
- **Токены:** комментарии и issue публикуются через `GITHUB_TOKEN` (события от
  него не запускают воркфлоу — агент не отвечает на себя); ветка и pull request
  идут через fine-grained токен `AGENT_GITHUB_TOKEN` (права только на Contents
  и Pull requests), поэтому на PR агента автоматически запускается CI.
- **Ограничения:** `timeout-minutes: 15` у задания, параллельные запуски
  ограничены по номеру issue или PR (`concurrency`).
- **Где смотреть результаты:** комментарии в issue и pull request, логи прогонов
  — Actions → opencode.

Секреты репозитория (Settings → Secrets and variables → Actions):
`OPENCODE_API_KEY` (ключ модели) и `AGENT_GITHUB_TOKEN` (fine-grained токен для
веток и PR).

---

<details>
<summary>Автоматические тесты Хекслета</summary>

Тесты запускаются на каждый коммит. За запуск отвечает файл `.github/workflows/hexlet-check.yml` — не удаляйте и не переименовывайте ни его, ни репозиторий.

</details>

## О Хекслете

[Хекслет](https://ru.hexlet.io/) — школа программирования: авторские программы обучения с практикой, поддержкой наставников и реальными проектами, которые остаются в резюме. Этот репозиторий — один из таких проектов.