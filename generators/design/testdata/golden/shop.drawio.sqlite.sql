CREATE TABLE customers
(
    id        integer PRIMARY KEY,
    email     varchar(120) NOT NULL UNIQUE,
    full_name text
);

CREATE TABLE orders
(
    id          integer PRIMARY KEY,
    customer_id integer NOT NULL,
    total       decimal(12, 2),
    CONSTRAINT orders_customer_id_fkey FOREIGN KEY (customer_id) REFERENCES customers (id)
);

CREATE TABLE product_items
(
    id       integer PRIMARY KEY,
    title    varchar(200) NOT NULL,
    quantity integer,
    order_id bigint       NOT NULL,
    CONSTRAINT product_items_order_id_fkey FOREIGN KEY (order_id) REFERENCES orders (id)
);
