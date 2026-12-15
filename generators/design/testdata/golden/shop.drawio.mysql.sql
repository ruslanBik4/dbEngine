CREATE TABLE customers
(
    id        int          NOT NULL AUTO_INCREMENT PRIMARY KEY,
    email     varchar(120) NOT NULL UNIQUE,
    full_name text
);

CREATE TABLE orders
(
    id          bigint NOT NULL AUTO_INCREMENT PRIMARY KEY,
    customer_id int    NOT NULL,
    total       decimal(12, 2),
    CONSTRAINT orders_customer_id_fkey FOREIGN KEY (customer_id) REFERENCES customers (id)
);

CREATE TABLE product_items
(
    id       int          NOT NULL AUTO_INCREMENT PRIMARY KEY,
    title    varchar(200) NOT NULL,
    quantity int,
    order_id bigint       NOT NULL,
    CONSTRAINT product_items_order_id_fkey FOREIGN KEY (order_id) REFERENCES orders (id)
);
