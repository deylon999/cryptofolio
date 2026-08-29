# cryptofolio

[![ci](https://github.com/deylon999/cryptofolio/actions/workflows/ci.yml/badge.svg)](https://github.com/deylon999/cryptofolio/actions/workflows/ci.yml)

Учёт криптопортфеля. Записываешь покупки, сервис тянет цены с CoinGecko и считает, в плюсе ты или в минусе.

Go 1.25, PostgreSQL 16, chi.

## Запуск

    cp .env.example .env
    docker compose up -d --build

Поднимется на :8080, миграции накатятся сами. Если 5432 занят локальным постгресом — поменяй `DB_PORT` в `.env` и порт в `DATABASE_URL`.

## API

Токен из `/v1/auth/register` или `/v1/auth/login`, дальше везде `Authorization: Bearer <token>`.

    POST   /v1/auth/register
    POST   /v1/auth/login
    POST   /v1/holdings
    GET    /v1/holdings
    GET    /v1/holdings/{id}
    PATCH  /v1/holdings/{id}
    DELETE /v1/holdings/{id}
    GET    /v1/portfolio/summary?vs=usd

Holding — это одна покупка, а не остаток по монете. Купил биткоин трижды — в базе три записи, сводка свернёт их в позицию со средневзвешенной ценой.

    curl -s localhost:8080/v1/holdings -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
      -d '{"coin_id":"bitcoin","symbol":"BTC","quantity":"0.35","buy_price":"41200.50","bought_at":"2024-11-02T00:00:00Z"}'

`coin_id` — id монеты в CoinGecko (`bitcoin`, `avalanche-2`), не тикер. Незнакомый ляжет в базу и вернётся в сводке в поле `unpriced` — обычно так про опечатку и узнаёшь.

## Почему так

Деньги — `decimal.Decimal` и `NUMERIC(38,18)`, суммы в JSON строками: JSON-число у клиента станет float64, а тут 0.1 + 0.2 обязано давать 0.3.

Цены кэшируются на минуту, параллельные промахи схлопываются в один запрос через singleflight — бесплатный CoinGecko даёт анониму пару десятков запросов в минуту.

Миграции вшиты в бинарник и катятся на старте под advisory lock. Ради двух файлов golang-migrate тащить незачем.

## Чего нет

- refresh-токенов, JWT живёт сутки
- пагинации в списке покупок, личному портфелю она не нужна
- запасного поставщика цен: CoinGecko лёг — сводка отдаёт 503, а не протухшее число
- конвертации валют, поэтому портфель считается в одной

## Тесты

    make test
    make test-integration   # нужен: docker compose up -d db

Плотно покрыты два места, где ошибиться дороже всего: расчёт прибыли и убытка и кэш цен под параллельной нагрузкой.
