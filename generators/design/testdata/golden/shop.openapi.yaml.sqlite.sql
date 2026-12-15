-- a buyer
CREATE TABLE customers
(
    id        integer PRIMARY KEY,
    email     varchar(120) NOT NULL,
    full_name text
);

CREATE TABLE coupons
(
    code    text PRIMARY KEY,
    percent integer
);

CREATE TABLE orders
(
    id          integer PRIMARY KEY,
    customer_id integer NOT NULL,
    status      text    NOT NULL CHECK (status IN ('new', 'paid', 'shipped')),
    total       double DEFAULT 0,
    created_at  datetime,
    tags        json,
    payment     json,
    coupon_id   text,
    CONSTRAINT orders_customer_id_fkey FOREIGN KEY (customer_id) REFERENCES customers (id),
    CONSTRAINT orders_coupon_id_fkey FOREIGN KEY (coupon_id) REFERENCES coupons (code) ON DELETE SET NULL
);

CREATE TABLE shipments
(
    id       integer PRIMARY KEY,
    uuid     uuid,
    archived boolean DEFAULT FALSE,
    order_id bigint,
    kind     text CHECK (kind IN ('post', 'courier')),
    CONSTRAINT shipments_order_id_fkey FOREIGN KEY (order_id) REFERENCES orders (id) ON DELETE SET NULL
);
