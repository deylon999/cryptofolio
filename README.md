# cryptofolio

[![ci](https://github.com/deylon999/cryptofolio/actions/workflows/ci.yml/badge.svg)](https://github.com/deylon999/cryptofolio/actions/workflows/ci.yml)

Учёт криптопортфеля. Записываешь покупки и продажи, сервис тянет цены с CoinGecko и считает, в плюсе ты или в минусе.

Go 1.25, PostgreSQL 16, chi.

## Запуск

    cp .env.example .env
    docker compose up -d --build

Поднимется на :8080, миграции накатятся сами. Если 5432 занят локальным постгресом — поменяй `DB_PORT` в `.env` и порт в `DATABASE_URL`.

## API

Токен из `/v1/auth/register` или `/v1/auth/login`, дальше везде `Authorization: Bearer <token>`.

    POST   /v1/auth/register
    POST   /v1/auth/login
    POST   /v1/transactions
    GET    /v1/transactions
    GET    /v1/transactions/{id}
    PATCH  /v1/transactions/{id}
    DELETE /v1/transactions/{id}
    GET    /v1/portfolio/summary?vs=usd
    GET    /healthz

Хранятся сделки, а не остатки. Купил биткоин трижды — в базе три записи, сводка сама сворачивает их в позицию.

    curl -s localhost:8080/v1/transactions -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
      -d '{"coin_id":"bitcoin","symbol":"BTC","quantity":"2","price":"50000","executed_at":"2025-01-10T00:00:00Z"}'

    curl -s localhost:8080/v1/transactions -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
      -d '{"coin_id":"bitcoin","symbol":"BTC","side":"sell","quantity":"1","price":"60000","executed_at":"2025-06-01T00:00:00Z"}'

`side` — `buy` или `sell`, по умолчанию `buy`. `coin_id` — id монеты в CoinGecko (`bitcoin`, `avalanche-2`), не тикер. Незнакомый ляжет в базу и вернётся в сводке в поле `unpriced` — обычно так про опечатку и узнаёшь.

## Тесты

    make test
    make test-integration   # нужен: docker compose up -d db

Плотно покрыты два места, где ошибиться дороже всего: расчёт прибыли и убытка и кэш цен под параллельной нагрузкой.
