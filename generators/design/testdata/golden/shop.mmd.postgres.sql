CREATE TABLE users
(
    id         serial PRIMARY KEY,
    email      varchar(255) UNIQUE,
    name       text,
    is_admin   boolean,
    created_at timestamptz
);

COMMENT ON COLUMN users.email IS 'login';

CREATE TABLE orders
(
    id         bigserial PRIMARY KEY,
    user_id    integer NOT NULL,
    status     text,
    total      numeric(12, 2),
    created_at timestamp,
    CONSTRAINT orders_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id)
);

CREATE TABLE categories
(
    id    serial PRIMARY KEY,
    title text UNIQUE
);

CREATE TABLE products
(
    id          bigserial PRIMARY KEY,
    sku         varchar(32) UNIQUE,
    title       text,
    price       numeric(10, 2),
    category_id integer,
    CONSTRAINT products_category_id_fkey FOREIGN KEY (category_id) REFERENCES categories (id) ON DELETE SET NULL
);

CREATE TABLE order_items
(
    order_id   bigint NOT NULL,
    product_id bigint NOT NULL,
    qty        smallint,
    price      numeric(10, 2),
    PRIMARY KEY (order_id, product_id),
    CONSTRAINT order_items_order_id_fkey FOREIGN KEY (order_id) REFERENCES orders (id),
    CONSTRAINT order_items_product_id_fkey FOREIGN KEY (product_id) REFERENCES products (id)
);

CREATE TABLE tags
(
    id   serial PRIMARY KEY,
    name text UNIQUE
);

CREATE TABLE profiles
(
    id      serial PRIMARY KEY,
    bio     text,
    user_id integer NOT NULL UNIQUE,
    CONSTRAINT profiles_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id)
);

COMMENT ON COLUMN profiles.bio IS 'about me';

CREATE TABLE products_tags
(
    products_id bigint  NOT NULL,
    tags_id     integer NOT NULL,
    PRIMARY KEY (products_id, tags_id),
    CONSTRAINT products_tags_products_id_fkey FOREIGN KEY (products_id) REFERENCES products (id) ON DELETE CASCADE,
    CONSTRAINT products_tags_tags_id_fkey FOREIGN KEY (tags_id) REFERENCES tags (id) ON DELETE CASCADE
);
