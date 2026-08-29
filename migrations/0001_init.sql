CREATE EXTENSION IF NOT EXISTS citext;

CREATE TABLE users (
    id            UUID PRIMARY KEY,
    email         CITEXT      NOT NULL UNIQUE,
    password_hash TEXT        NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE holdings (
    id           UUID PRIMARY KEY,
    user_id      UUID           NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    coin_id      TEXT           NOT NULL,
    symbol       TEXT           NOT NULL,
    quantity     NUMERIC(38,18) NOT NULL CHECK (quantity > 0),
    buy_price    NUMERIC(38,18) NOT NULL CHECK (buy_price >= 0),
    buy_currency TEXT           NOT NULL DEFAULT 'usd',
    bought_at    TIMESTAMPTZ    NOT NULL,
    created_at   TIMESTAMPTZ    NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ    NOT NULL DEFAULT now()
);

CREATE INDEX holdings_user_bought_at_idx ON holdings (user_id, bought_at DESC);
