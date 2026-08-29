ALTER TABLE holdings RENAME TO transactions;

ALTER TABLE transactions RENAME COLUMN buy_price TO price;
ALTER TABLE transactions RENAME COLUMN buy_currency TO currency;
ALTER TABLE transactions RENAME COLUMN bought_at TO executed_at;

ALTER TABLE transactions RENAME CONSTRAINT holdings_pkey TO transactions_pkey;
ALTER TABLE transactions RENAME CONSTRAINT holdings_user_id_fkey TO transactions_user_id_fkey;
ALTER TABLE transactions RENAME CONSTRAINT holdings_quantity_check TO transactions_quantity_check;
ALTER TABLE transactions RENAME CONSTRAINT holdings_buy_price_check TO transactions_price_check;
ALTER INDEX holdings_user_bought_at_idx RENAME TO transactions_user_executed_at_idx;

-- Всё, что уже лежит в таблице, — покупки. DEFAULT нужен только чтобы их
-- заполнить, дальше сторона указывается явно.
ALTER TABLE transactions ADD COLUMN side TEXT NOT NULL DEFAULT 'buy'
    CONSTRAINT transactions_side_check CHECK (side IN ('buy', 'sell'));
ALTER TABLE transactions ALTER COLUMN side DROP DEFAULT;
