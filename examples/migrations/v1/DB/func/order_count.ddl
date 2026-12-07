CREATE OR REPLACE FUNCTION order_count(customer integer) RETURNS bigint
    LANGUAGE sql
    STABLE AS
$$
SELECT count(*)
FROM orders
WHERE id_customer = customer
$$;
