WITH user_ids AS (
    SELECT array_agg(id) AS ids FROM users
)

INSERT INTO orders (user_id, price, items, is_delivered, created_at)
SELECT 
    user_ids.ids[floor(random() * array_length(user_ids.ids, 1) + 1)],
    round((random() * 9900 + 100)::numeric, 2),
    floor(random() * 10 + 1)::int,
    (random() > 0.5),
    NOW() - (random() * interval '90 days')
FROM generate_series(1, 10000)
CROSS JOIN user_ids;

EXPLAIN SELECT * FROM orders;
EXPLAIN SELECT * FROM orders where user_id='94fa561f-55ac-4294-9ba4-c3ad52e3e3fa';
EXPLAIN SELECT * FROM orders WHERE created_at > '2026-06-15';
EXPLAIN SELECT * FROM orders WHERE user_id <> '94fa561f-55ac-4294-9ba4-c3ad52e3e3fa' AND price > 100 AND created_at > '2026-06-15' ORDER BY created_at DESC;
EXPLAIN ANALYZE SELECT * FROM orders WHERE user_id <> '94fa561f-55ac-4294-9ba4-c3ad52e3e3fa' AND price > 100 AND created_at > '2026-06-15' ORDER BY created_at DESC;