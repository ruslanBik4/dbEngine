CREATE TABLE customers
(
    id   SERIAL            NOT NULL,
    name character varying NOT NULL,
    PRIMARY KEY (id)
);

INSERT INTO customers (id, name)
VALUES (1, 'Ann'),
       (2, 'Bob');
