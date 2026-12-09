CREATE TABLE users
(
    id         integer PRIMARY KEY,
    email      varchar(255) UNIQUE,
    name       varchar(100),
    created_at datetime
);

CREATE TABLE products
(
    id    integer PRIMARY KEY,
    sku   varchar(32) UNIQUE,
    title text,
    price decimal(10, 2)
);

CREATE TABLE orders
(
    id         integer PRIMARY KEY,
    user_id    integer,
    total      decimal(12, 2),
    created_at datetime,
    CONSTRAINT orders_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id)
);

CREATE TABLE order_items
(
    order_id   bigint NOT NULL,
    product_id bigint NOT NULL,
    qty        smallint,
    PRIMARY KEY (order_id, product_id),
    CONSTRAINT order_items_order_id_fkey FOREIGN KEY (order_id) REFERENCES orders (id),
    CONSTRAINT order_items_product_id_fkey FOREIGN KEY (product_id) REFERENCES products (id)
);
