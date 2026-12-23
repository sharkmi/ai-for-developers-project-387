# Многоступенчатая сборка: фронтенд (Node) → бинарник сервера (Go) → рантайм.
#
# Этап 1 собирает фронтенд в web/dist, этап 2 — Go-бинарник со встроенным
# фронтендом (web/embed.go, go:embed), этап 3 оставляет в рантайм-образе
# только бинарник. SQLite — чистый Go (modernc.org/sqlite), поэтому CGO не
# нужен, бинарник статический и рантайм может быть минимальным.

# --- Этап 1: сборка фронтенда ---
FROM node:26.13.1-alpine AS web-build
WORKDIR /build/web
# Сначала зависимости: слой кэшируется, пока не меняются манифесты пакетов
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

# --- Этап 2: сборка бинарника сервера ---
FROM golang:1.27.5-alpine AS go-build
WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY web/embed.go ./web/
# Фронтенд с этапа 1: go:embed в web/embed.go встраивает web/dist в бинарник
COPY --from=web-build /build/web/dist ./web/dist
RUN CGO_ENABLED=0 go build -o /server ./cmd/server

# --- Этап 3: рантайм — alpine только с бинарником ---
# Компромисс: контейнер работает от root. Для продакшена best practice —
# отдельный non-root пользователь, но это учебный проект, упрощаем.
FROM alpine:3.25
COPY --from=go-build /server /usr/local/bin/server
# Порт берётся из переменной окружения $PORT (её выставляют хостинги вроде
# Render/Railway и автопроверку проекта); если $PORT не задан, сервер
# слушает :8080. EXPOSE — только декларация, на реальный порт не влияет.
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/server"]
# База — в памяти: контейнер стартует без внешних зависимостей (ни отдельной
# базы данных, ни смонтированного диска). Данные теряются при перезапуске.
CMD ["-db", ":memory:"]
