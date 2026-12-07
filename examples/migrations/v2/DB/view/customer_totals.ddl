-- v2: the view gains a column
CREATE OR REPLACE VIEW customer_totals AS
SELECT c.id, c.name, sum(o.total) AS total, count(o.id) AS orders
FROM customers c
         JOIN orders o ON o.id_customer = c.id
GROUP BY c.id, c.name;
