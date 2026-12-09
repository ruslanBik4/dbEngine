CREATE TABLE users
(
    id         int                                 NOT NULL AUTO_INCREMENT PRIMARY KEY,
    email      varchar(255)                        NOT NULL UNIQUE COMMENT 'login',
    name       varchar(100),
    is_admin   boolean   DEFAULT FALSE             NOT NULL,
    created_at timestamp DEFAULT CURRENT_TIMESTAMP NOT NULL
) COMMENT='People who buy';

CREATE TABLE categories
(
    id    int          NOT NULL AUTO_INCREMENT PRIMARY KEY,
    title varchar(100) NOT NULL UNIQUE
);

CREATE TABLE products
(
    id          bigint                   NOT NULL AUTO_INCREMENT PRIMARY KEY,
    sku         varchar(32)              NOT NULL,
    title       varchar(255)             NOT NULL,
    price       decimal(10, 2) DEFAULT 0 NOT NULL,
    tags        json,
    meta        json,
    category_id int,
    CONSTRAINT products_sku_key UNIQUE (sku),
    CONSTRAINT products_category_id_fkey FOREIGN KEY (category_id) REFERENCES categories (id)
);

CREATE INDEX products_category_id_title_idx ON products (category_id, title);

CREATE TABLE orders
(
    id         bigint                                                                NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_id    int                                                                   NOT NULL,
    status     ENUM('new', 'paid', 'shipped', 'cancelled') DEFAULT 'new'             NOT NULL,
    total      decimal(12, 2)                              DEFAULT 0                 NOT NULL,
    note       text COMMENT 'Free text from the buyer',
    created_at datetime                                    DEFAULT CURRENT_TIMESTAMP NOT NULL,
    CONSTRAINT orders_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);

CREATE TABLE order_items
(
    order_id   bigint             NOT NULL,
    product_id bigint             NOT NULL,
    qty        smallint DEFAULT 1 NOT NULL,
    price      decimal(10, 2)     NOT NULL,
    PRIMARY KEY (order_id, product_id),
    CONSTRAINT order_items_order_id_fkey FOREIGN KEY (order_id) REFERENCES orders (id) ON DELETE CASCADE,
    CONSTRAINT order_items_product_id_fkey FOREIGN KEY (product_id) REFERENCES products (id)
);

CREATE INDEX order_items_product_id_idx ON order_items (product_id);

CREATE TABLE products_categories
(
    products_id   bigint NOT NULL,
    categories_id int    NOT NULL,
    PRIMARY KEY (products_id, categories_id),
    CONSTRAINT products_categories_products_id_fkey FOREIGN KEY (products_id) REFERENCES products (id) ON DELETE CASCADE,
    CONSTRAINT products_categories_categories_id_fkey FOREIGN KEY (categories_id) REFERENCES categories (id) ON DELETE CASCADE
);
