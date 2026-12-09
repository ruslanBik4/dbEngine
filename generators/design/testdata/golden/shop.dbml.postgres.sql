CREATE TYPE order_status AS ENUM ('new', 'paid', 'shipped', 'cancelled');

CREATE TABLE users
(
    id         serial PRIMARY KEY,
    email      varchar(255)                          NOT NULL UNIQUE,
    name       varchar(100),
    is_admin   boolean     DEFAULT FALSE             NOT NULL,
    created_at timestamptz DEFAULT CURRENT_TIMESTAMP NOT NULL
);

COMMENT ON TABLE users IS 'People who buy';
COMMENT ON COLUMN users.email IS 'login';

CREATE TABLE categories
(
    id    serial PRIMARY KEY,
    title varchar(100) NOT NULL UNIQUE
);

CREATE TABLE products
(
    id          bigserial PRIMARY KEY,
    sku         varchar(32)              NOT NULL,
    title       text                     NOT NULL,
    price       numeric(10, 2) DEFAULT 0 NOT NULL,
    tags        text[],
    meta        jsonb,
    category_id integer,
    CONSTRAINT products_sku_key UNIQUE (sku),
    CONSTRAINT products_category_id_fkey FOREIGN KEY (category_id) REFERENCES categories (id)
);

CREATE INDEX products_category_id_title_idx ON products (category_id, title);

CREATE TABLE orders
(
    id         bigserial PRIMARY KEY,
    user_id    integer                                  NOT NULL,
    status     order_status   DEFAULT 'new'             NOT NULL,
    total      numeric(12, 2) DEFAULT 0                 NOT NULL,
    note       text,
    created_at timestamp      DEFAULT CURRENT_TIMESTAMP NOT NULL,
    CONSTRAINT orders_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);

COMMENT ON COLUMN orders.note IS 'Free text from the buyer';

CREATE TABLE order_items
(
    order_id   bigint             NOT NULL,
    product_id bigint             NOT NULL,
    qty        smallint DEFAULT 1 NOT NULL,
    price      numeric(10, 2)     NOT NULL,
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
