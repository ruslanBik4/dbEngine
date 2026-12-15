CREATE TABLE customers
(
    id        int          NOT NULL AUTO_INCREMENT PRIMARY KEY,
    email     varchar(120) NOT NULL,
    full_name text
) COMMENT='a buyer';

CREATE TABLE coupons
(
    code    varchar(255) PRIMARY KEY,
    percent int
);

CREATE TABLE orders
(
    id          bigint                         NOT NULL AUTO_INCREMENT PRIMARY KEY,
    customer_id int                            NOT NULL,
    status      ENUM('new', 'paid', 'shipped') NOT NULL,
    total       double DEFAULT 0,
    created_at  datetime,
    tags        json,
    payment     json,
    coupon_id   varchar(255),
    CONSTRAINT orders_customer_id_fkey FOREIGN KEY (customer_id) REFERENCES customers (id),
    CONSTRAINT orders_coupon_id_fkey FOREIGN KEY (coupon_id) REFERENCES coupons (code) ON DELETE SET NULL
);

CREATE TABLE shipments
(
    id       int NOT NULL AUTO_INCREMENT PRIMARY KEY,
    uuid     char(36),
    archived boolean DEFAULT FALSE,
    order_id bigint,
    kind     ENUM('post', 'courier'),
    CONSTRAINT shipments_order_id_fkey FOREIGN KEY (order_id) REFERENCES orders (id) ON DELETE SET NULL
);
