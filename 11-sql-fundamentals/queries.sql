-- Get user by id
SELECT (id, username) FROM users WHERE id = '94fa561f-55ac-4294-9ba4-c3ad52e3e3fa';
-- Expected:
--   (94fa561f-55ac-4294-9ba4-c3ad52e3e3fa,"John Doe")
--   (1 row)

-- Get order by id
SELECT (id, user_id, price, items, is_delivered) FROM orders WHERE id = '084d2062-43a9-4110-876b-14bdd13b3610';
-- Expected:
--   (084d2062-43a9-4110-876b-14bdd13b3610,94fa561f-55ac-4294-9ba4-c3ad52e3e3fa,100,3,t)
--   (1 row)

-- Get orders by user_id
SELECT (id, user_id, price, items, is_delivered) FROM orders WHERE user_id = '94fa561f-55ac-4294-9ba4-c3ad52e3e3fa';
-- Expected:
--   (084d2062-43a9-4110-876b-14bdd13b3610,94fa561f-55ac-4294-9ba4-c3ad52e3e3fa,100,3,t)
--   (1 row)

-- Get payment by id 
SELECT (id, user_id, order_id, fee, is_successfull) FROM payments WHERE id = 'ae37fca9-d3e4-4145-bd43-f15c4dff340d';
-- Expected:
--   (ae37fca9-d3e4-4145-bd43-f15c4dff340d,9c1deea8-4956-4d05-8e21-25965ce458ae,79a9d6e3-238d-49ad-9f65-b7505edae1d8,10,t)
--   (1 row)


-- Get payments by user_id
SELECT (id, user_id, order_id, fee, is_successfull) FROM payments WHERE user_id = '94fa561f-55ac-4294-9ba4-c3ad52e3e3fa';
-- Expected:
--   (30a6ecf4-c91c-4f06-9806-0cb207d8b9ab,94fa561f-55ac-4294-9ba4-c3ad52e3e3fa,084d2062-43a9-4110-876b-14bdd13b3610,0,t)
--   (1 row)

-- Get payments by ordeR_id
SELECT (id, user_id, order_id, fee, is_successfull) FROM payments WHERE order_id = '3076f05a-a310-466d-a3f9-cb286e4a5020';
-- Expected:
--   (0 rows)

-- Get all paid orders (INNER JOIN - everything from left table that has pair from right by 'ON' condition)
 SELECT o.user_id, p.id, o.price FROM orders o INNER JOIN payments p ON p.order_id = o.id; 
-- Expected:
--   user_id                              | id                                   | price
--   94fa561f-55ac-4294-9ba4-c3ad52e3e3fa | 30a6ecf4-c91c-4f06-9806-0cb207d8b9ab |   100
--   9c1deea8-4956-4d05-8e21-25965ce458ae | ae37fca9-d3e4-4145-bd43-f15c4dff340d |   500
--   (2 rows)

-- Get all orders and their payments (LEFT JOIN - pair for each row from left table, for mising - substitude as NULL)
SELECT o.user_id, p.id, o.price FROM orders o LEFT JOIN payments p ON p.order_id = o.id;
-- Expected:
--   user_id                              | id                                   | price
--   94fa561f-55ac-4294-9ba4-c3ad52e3e3fa | 30a6ecf4-c91c-4f06-9806-0cb207d8b9ab |   100
--   9c1deea8-4956-4d05-8e21-25965ce458ae | ae37fca9-d3e4-4145-bd43-f15c4dff340d |   500
--   9c1deea8-4956-4d05-8e21-25965ce458ae | NULL                                 |   250
--   (3 rows)

-- Get all orders without payment
SELECT o.user_id, p.id, o.price FROM orders o LEFT JOIN payments p ON p.order_id = o.id WHERE p.id is NULL; 
-- Expected:
--   user_id                              | id   | price
--   9c1deea8-4956-4d05-8e21-25965ce458ae | NULL |   250
--   (1 row)

-- Get all orders without payment with username
SELECT u.username, o.price FROM orders o LEFT JOIN payments p ON p.order_id = o.id LEFT JOIN users u ON u.id = o.user_id WHERE p.id is NULL; 
-- Expected:
--   username   | price
--   Rose Smith |   250
--   (1 row)

-- How many orders user have?
SELECT u.username, COUNT(o.id) FROM orders o FULL JOIN users u ON u.id = o.user_id GROUP BY u.username; 
-- Expected:
--   username     | count
--   Rose Smith   |     2
--   John Doe     |     1
--   Broke Ashell |     0
--   (3 rows)

-- How many orders user who bought items for more than 500
SELECT u.username, SUM(o.price) FROM orders o LEFT JOIN users u ON u.id = o.user_id GROUP BY u.username HAVING SUM(o.price) > 500; 
-- Expected:
--   username   | sum
--   Rose Smith | 750
--   (1 row)
