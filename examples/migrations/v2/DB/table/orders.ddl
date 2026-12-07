-- v2 changes:
--   total   integer      -> numeric(12,2)   (type change, used by a view)
--   notes   jsonb[]      -> jsonb           (array -> json keeps every element)
--   labels  text[]       -> text            (array -> scalar: refused, data could be lost)
--   paid_at                                 (new nullable column)
--   comment                                 (new NOT NULL column with default)
CREATE TABLE orders
(
    id          SERIAL         NOT NULL,
    id_customer integer        NOT NULL,
    status      order_status   NOT NULL DEFAULT 'new',
    total       numeric(12, 2) NOT NULL DEFAULT 0,
    notes       jsonb          NOT NULL DEFAULT '[]',
    meta        jsonb          NOT NULL DEFAULT '[]',
    labels      text           NOT NULL DEFAULT '',
    paid_at     timestamptz,
    comment     text           NOT NULL DEFAULT '',
    PRIMARY KEY (id)
);

ALTER TABLE orders
    ADD CONSTRAINT orders_customer_fk FOREIGN KEY (id_customer)
        REFERENCES customers ON UPDATE CASCADE ON DELETE RESTRICT;

CREATE INDEX IF NOT EXISTS orders_paid_at_idx ON orders (paid_at) WHERE paid_at IS NOT NULL;

INSERT INTO orders (id, id_customer, total)
VALUES (1, 1, 100),
       (2, 2, 250);
