-- До создания индекса
EXPLAIN ANALYZE SELECT * FROM orders WHERE created_at > now() - interval '30 days' ORDER BY created_at DESC, id DESC LIMIT 10;
/*
Limit  (cost=13.75..13.78 rows=10 width=28) (actual time=0.156..0.158 rows=10.00 loops=1)
  Buffers: shared hit=10
  ->  Sort  (cost=13.75..13.85 rows=39 width=28) (actual time=0.155..0.156 rows=10.00 loops=1)
        Sort Key: created_at DESC, id DESC
        Sort Method: top-N heapsort  Memory: 26kB
        Buffers: shared hit=10
        ->  Seq Scan on orders  (cost=0.00..12.91 rows=39 width=28) (actual time=0.015..0.107 rows=40.00 loops=1)
              Filter: (created_at > (now() - '30 days'::interval))
              Rows Removed by Filter: 469
              Buffers: shared hit=4
Planning:
  Buffers: shared hit=6 dirtied=1
Planning Time: 1.020 ms
Execution Time: 0.181 ms
*/

CREATE INDEX idx_orders_created_at_id ON orders (created_at DESC, id DESC);

SELECT * FROM orders WHERE created_at > now() - interval '30 days' ORDER BY created_at DESC, id DESC LIMIT 10;

-- После создания индекса
EXPLAIN ANALYZE SELECT * FROM orders WHERE created_at > now() - interval '30 days' ORDER BY created_at DESC, id DESC LIMIT 10;
/*
Limit  (cost=0.28..5.58 rows=10 width=28) (actual time=0.020..0.025 rows=10.00 loops=1)
  Buffers: shared hit=9
  ->  Index Scan using idx_orders_created_at_id on orders  (cost=0.28..20.96 rows=39 width=28) (actual time=0.019..0.024 rows=10.00 loops=1)
        Index Cond: (created_at > (now() - '30 days'::interval))
        Index Searches: 1
        Buffers: shared hit=9
Planning Time: 0.092 ms
Execution Time: 0.037 ms
*/

/* PostgreSQL stopped at 10th line because index already sorted everything in way we need it */
