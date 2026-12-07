CREATE OR REPLACE VIEW customer_totals AS
SELECT c.id, c.name, sum(o.total) AS total
FROM customers c
         JOIN orders o ON o.id_customer = c.id
GROUP BY c.id, c.name;
