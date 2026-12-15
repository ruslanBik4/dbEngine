CREATE TYPE status AS ENUM ('new', 'paid', 'shipped');

CREATE TYPE shipments_kind AS ENUM ('post', 'courier');

CREATE TABLE customers
(
    id        serial PRIMARY KEY,
    email     varchar(120) NOT NULL,
    full_name text
);

COMMENT ON TABLE customers IS 'a buyer';

CREATE TABLE coupons
(
    code    text PRIMARY KEY,
    percent integer
);

CREATE TABLE orders
(
    id          bigserial PRIMARY KEY,
    customer_id integer NOT NULL,
    status      status  NOT NULL,
    total       double precision DEFAULT 0,
    created_at  timestamp,
    tags        text[],
    payment     jsonb,
    coupon_id   text,
    CONSTRAINT orders_customer_id_fkey FOREIGN KEY (customer_id) REFERENCES customers (id),
    CONSTRAINT orders_coupon_id_fkey FOREIGN KEY (coupon_id) REFERENCES coupons (code) ON DELETE SET NULL
);

CREATE TABLE shipments
(
    id       serial PRIMARY KEY,
    uuid     uuid,
    archived boolean DEFAULT FALSE,
    order_id bigint,
    kind     shipments_kind,
    CONSTRAINT shipments_order_id_fkey FOREIGN KEY (order_id) REFERENCES orders (id) ON DELETE SET NULL
);
