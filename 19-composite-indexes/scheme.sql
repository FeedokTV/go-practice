CREATE TABLE users (
  id   serial PRIMARY KEY,
  name text NOT NULL
);

CREATE TABLE orders (
  id         serial PRIMARY KEY,
  user_id    int NOT NULL REFERENCES users(id),
  amount     numeric(10,2) NOT NULL,
  status     text NOT NULL,
  created_at timestamptz NOT NULL
);

INSERT INTO users (name)
SELECT 'user_' || g FROM generate_series(1, 100) g;

-- user 1: 60 orders
INSERT INTO orders (user_id, amount, status, created_at)
SELECT 1,
       round((random()*500)::numeric, 2),
       (ARRAY['new','paid','shipped','cancelled'])[1 + floor(random()*4)::int],
       now() - random() * interval '365 days'
FROM generate_series(1, 60);

INSERT INTO orders (user_id, amount, status, created_at)
SELECT u.id,
       round((random()*500)::numeric, 2),
       (ARRAY['new','paid','shipped','cancelled'])[1 + floor(random()*4)::int],
       now() - random() * interval '365 days'
FROM users u
CROSS JOIN LATERAL generate_series(1, u.id % 10) g
WHERE u.id > 1;