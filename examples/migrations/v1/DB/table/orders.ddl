CREATE TABLE orders
(
    id          SERIAL       NOT NULL,
    id_customer integer      NOT NULL,
    status      order_status NOT NULL DEFAULT 'new',
    total       integer      NOT NULL DEFAULT 0,
    notes       jsonb[]      NOT NULL DEFAULT '{}',
    meta        jsonb        NOT NULL DEFAULT '[]',
    labels      text[]       NOT NULL DEFAULT '{}',
    PRIMARY KEY (id)
);

ALTER TABLE orders
    ADD CONSTRAINT orders_customer_fk FOREIGN KEY (id_customer)
        REFERENCES customers ON UPDATE CASCADE ON DELETE RESTRICT;

INSERT INTO orders (id, id_customer, total, notes, labels)
VALUES (1, 1, 100, ARRAY ['{
    "by": "ann"
}'::jsonb], '{gift}'),
       (2, 2, 250, '{}', '{}');
