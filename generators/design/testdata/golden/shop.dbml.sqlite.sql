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
    sku         varchar(32)              NOT NULL,
    title       text                     NOT NULL,
    price       decimal(10, 2) DEFAULT 0 NOT NULL,
    tags        json,
    meta        json,
    category_id integer,
    CONSTRAINT products_sku_key UNIQUE (sku),
    CONSTRAINT products_category_id_fkey FOREIGN KEY (category_id) REFERENCES categories (id)
);

CREATE INDEX products_category_id_title_idx ON products (category_id, title);

CREATE TABLE orders
(
    id         integer PRIMARY KEY,
    user_id    integer                                  NOT NULL,
    status     text           DEFAULT 'new'             NOT NULL CHECK (status IN ('new', 'paid', 'shipped', 'cancelled')),
    total      decimal(12, 2) DEFAULT 0                 NOT NULL,
    -- Free text from the buyer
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

CREATE TABLE products_categories
(
    products_id   bigint  NOT NULL,
    categories_id integer NOT NULL,
    PRIMARY KEY (products_id, categories_id),
    CONSTRAINT products_categories_products_id_fkey FOREIGN KEY (products_id) REFERENCES products (id) ON DELETE CASCADE,
    CONSTRAINT products_categories_categories_id_fkey FOREIGN KEY (categories_id) REFERENCES categories (id) ON DELETE CASCADE
);
