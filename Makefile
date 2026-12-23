.PHONY: build test lint run web-install web-build web-dev docker-build docker-up docker-down contracts-install generate test-e2e clean check fix vuln hooks

## Собрать фронтенд и бинарник сервера
build: web-build
	go build -o bin/server ./cmd/server

## Установить зависимости фронтенда
web-install:
	cd web && npm install --no-audit --no-fund

## Собрать фронтенд в web/dist (встраивается в бинарник через go:embed)
web-build: web-install
	cd web && npm run build

## Запустить сервер на :8080 с базой bookings.db
run:
	go run ./cmd/server

## Запустить фронтенд в режиме разработки (vite + прокси на :8080)
web-dev:
	cd web && npm run dev

## Собрать Docker-образ (compose присваивает ему имя <проект>-<сервис>)
docker-build:
	docker compose build

## Запустить сервис через docker-compose (сервер на :8080, база в именованном volume)
docker-up:
	docker compose up -d --build

## Остановить сервис и удалить контейнеры (volume с базой сохраняется)
docker-down:
	docker compose down

## Установить зависимости контрактов TypeSpec (каталог contracts/)
contracts-install:
	cd contracts && npm install --no-audit --no-fund

## Сгенерировать артефакты контракта одним вызовом: tsp compile → openapi.yaml,
## затем openapi-typescript → web/src/api/schema.d.ts (клиентский SDK для фронтенда)
generate: contracts-install
	cd contracts && npm run generate

## Тесты Go
test:
	go test ./...

## Проверка форматирования и линтеры
lint:
	@out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "gofmt не соблюдён:"; echo "$$out"; exit 1; fi
	cd web && npm run lint

clean:
	rm -rf bin

# --- Гейты качества (dev-quality-gates) ---
# Версии инструментов закреплены в mise.toml; govulncheck — версия ниже.

GOVULNCHECK := golang.org/x/vuln/cmd/govulncheck@v1.11.0

## Браузерный e2e-тест (Playwright) основного сценария бронирования: поднимает
## настоящий сервер (go run, база в памяти, порт 8081) и гоняет сценарий в
## браузере без подмены ответов API. Браузер ставится идемпотентно.
test-e2e:
	cd web && npx playwright install chromium
	cd web && npm run test:e2e

## Все проверки (то же, что запускает CI): линтеры, типы, тесты, секреты, орфография, уязвимости
check:
	mise run check
	@$(MAKE) --no-print-directory test-e2e
	@$(MAKE) --no-print-directory vuln

## Безопасные автофиксы: форматирование и правки линтеров
fix:
	mise run fix

## Известные уязвимости Go-модулей и стандартной библиотеки, которые мы вызываем (нужен интернет)
vuln:
	go run $(GOVULNCHECK) ./...

## Установить git-хуки (hk): pre-commit — изменённые файлы, pre-push — make check
hooks:
	mise exec -- hk install --mise
