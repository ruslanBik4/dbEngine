-- Tables of the example, applied by schema.Apply (go run ./initdb or the program itself).
CREATE TABLE IF NOT EXISTS customers
(
    id         INTEGER PRIMARY KEY,
    name       VARCHAR(100) NOT NULL,
    email      VARCHAR(100) NOT NULL UNIQUE,
    vip        BOOLEAN      NOT NULL DEFAULT 0,
    created_at DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS orders
(
    id          INTEGER PRIMARY KEY,
    customer_id INTEGER        NOT NULL REFERENCES customers (id) ON DELETE CASCADE,
    total       DECIMAL(10, 2) NOT NULL,
    note        TEXT,
    shipped_at  DATETIME
);
