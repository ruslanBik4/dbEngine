CREATE TABLE users
(
    id         int NOT NULL AUTO_INCREMENT PRIMARY KEY,
    email      varchar(255) UNIQUE COMMENT 'login',
    name       text,
    is_admin   boolean,
    created_at timestamp
);

CREATE TABLE orders
(
    id         bigint NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_id    int    NOT NULL,
    status     text,
    total      decimal(12, 2),
    created_at datetime,
    CONSTRAINT orders_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id)
);

CREATE TABLE categories
(
    id    int NOT NULL AUTO_INCREMENT PRIMARY KEY,
    title varchar(255) UNIQUE
);

CREATE TABLE products
(
    id          bigint NOT NULL AUTO_INCREMENT PRIMARY KEY,
    sku         varchar(32) UNIQUE,
    title       text,
    price       decimal(10, 2),
    category_id int,
    CONSTRAINT products_category_id_fkey FOREIGN KEY (category_id) REFERENCES categories (id) ON DELETE SET NULL
);

CREATE TABLE order_items
(
    order_id   bigint NOT NULL,
    product_id bigint NOT NULL,
    qty        smallint,
    price      decimal(10, 2),
    PRIMARY KEY (order_id, product_id),
    CONSTRAINT order_items_order_id_fkey FOREIGN KEY (order_id) REFERENCES orders (id),
    CONSTRAINT order_items_product_id_fkey FOREIGN KEY (product_id) REFERENCES products (id)
);

CREATE TABLE tags
(
    id   int NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name varchar(255) UNIQUE
);

CREATE TABLE profiles
(
    id      int NOT NULL AUTO_INCREMENT PRIMARY KEY,
    bio     text COMMENT 'about me',
    user_id int NOT NULL UNIQUE,
    CONSTRAINT profiles_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id)
);

CREATE TABLE products_tags
(
    products_id bigint NOT NULL,
    tags_id     int    NOT NULL,
    PRIMARY KEY (products_id, tags_id),
    CONSTRAINT products_tags_products_id_fkey FOREIGN KEY (products_id) REFERENCES products (id) ON DELETE CASCADE,
    CONSTRAINT products_tags_tags_id_fkey FOREIGN KEY (tags_id) REFERENCES tags (id) ON DELETE CASCADE
);
