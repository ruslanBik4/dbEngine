CREATE TABLE customer
(
    id        int          NOT NULL AUTO_INCREMENT PRIMARY KEY,
    email     varchar(120) NOT NULL UNIQUE,
    full_name text
);

CREATE TABLE ` order `
(
    id
    bigint
    NOT
    NULL
    AUTO_INCREMENT
    PRIMARY
    KEY,
    customer_id
    int
    NOT
    NULL,
    total
    decimal
(
    12,
    2
),
    created_at datetime,
    CONSTRAINT order_customer_id_fkey FOREIGN KEY
(
    customer_id
) REFERENCES customer
(
    id
)
    );

CREATE TABLE product
(
    id    int          NOT NULL AUTO_INCREMENT PRIMARY KEY,
    title varchar(200) NOT NULL
);

CREATE TABLE order_item
(
    order_id   bigint NOT NULL,
    product_id int    NOT NULL,
    quantity   int,
    PRIMARY KEY (order_id, product_id),
    CONSTRAINT order_item_order_id_fkey FOREIGN KEY (order_id) REFERENCES ` order ` (id),
    CONSTRAINT order_item_product_id_fkey FOREIGN KEY (product_id) REFERENCES product (id)
);
