-- People who buy
CREATE TABLE users
(
    id         integer PRIMARY KEY,
    -- login
    email      varchar(255)                       NOT NULL UNIQUE,
    name       varchar(100),
    is_admin   boolean  DEFAULT FALSE             NOT NULL,
    created_at datetime DEFAULT CURRENT_TIMESTAMP NOT NULL
);

CREATE TABLE categories
(
    id    integer PRIMARY KEY,
    title varchar(100) NOT NULL UNIQUE
);

CREATE TABLE products
(
    id          integer PRIMARY KEY,
    sku         varchar(32)              NOT NULL UNIQUE,
    title       text                     NOT NULL,
    price       decimal(10, 2) DEFAULT 0 NOT NULL,
    tags        json,
    meta        json,
    category_id integer,
    CONSTRAINT products_category_id_fkey FOREIGN KEY (category_id) REFERENCES categories (id) ON DELETE SET NULL
);

CREATE INDEX products_category_id_title_idx ON products (category_id, title);

CREATE TABLE labels
(
    id   integer PRIMARY KEY,
    name text NOT NULL UNIQUE
);

CREATE TABLE orders
(
    id         integer PRIMARY KEY,
    user_id    integer                                  NOT NULL,
    status     text           DEFAULT 'new'             NOT NULL CHECK (status IN ('new', 'paid', 'shipped')),
    total      decimal(12, 2) DEFAULT 0                 NOT NULL,
    note       text,
    created_at datetime       DEFAULT CURRENT_TIMESTAMP NOT NULL,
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

CREATE TABLE labels_products
(
    labels_id   integer NOT NULL,
    products_id bigint  NOT NULL,
    PRIMARY KEY (labels_id, products_id),
    CONSTRAINT labels_products_labels_id_fkey FOREIGN KEY (labels_id) REFERENCES labels (id) ON DELETE CASCADE,
    CONSTRAINT labels_products_products_id_fkey FOREIGN KEY (products_id) REFERENCES products (id) ON DELETE CASCADE
);
