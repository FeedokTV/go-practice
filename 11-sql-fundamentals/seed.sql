INSERT INTO users (id, username, password_hash) 
VALUES ('94fa561f-55ac-4294-9ba4-c3ad52e3e3fa', 'John Doe', '1a2b3c4d5');

INSERT INTO users (id, username, password_hash) 
VALUES ('9c1deea8-4956-4d05-8e21-25965ce458ae', 'Rose Smith', '234902834lssdf');

INSERT INTO users (id, username, password_hash) 
VALUES ('01743da9-f7dc-49ce-873c-5cdcd4114133', 'Broke Ashell', 'blahblahblahs');

INSERT INTO orders (id, user_id, price, items, is_delivered, created_at)
    VALUES ('084d2062-43a9-4110-876b-14bdd13b3610', '94fa561f-55ac-4294-9ba4-c3ad52e3e3fa', 100, 3, true, '2026-03-14 09:42:18+01');

INSERT INTO orders (id, user_id, price, items, is_delivered, created_at)
    VALUES ('79a9d6e3-238d-49ad-9f65-b7505edae1d8', '9c1deea8-4956-4d05-8e21-25965ce458ae', 500, 10, false, '2026-07-28 19:11:05+02');

INSERT INTO orders (id, user_id, price, items, is_delivered, created_at)
    VALUES ('3076f05a-a310-466d-a3f9-cb286e4a5020', '9c1deea8-4956-4d05-8e21-25965ce458ae', 250, 1, false, '2026-11-05 14:27:53+01');

INSERT INTO payments (id, user_id, order_id, fee, is_successfull)
    VALUES('30a6ecf4-c91c-4f06-9806-0cb207d8b9ab', '94fa561f-55ac-4294-9ba4-c3ad52e3e3fa', '084d2062-43a9-4110-876b-14bdd13b3610', 0, true);

INSERT INTO payments (id, user_id, order_id, fee, is_successfull)
    VALUES('ae37fca9-d3e4-4145-bd43-f15c4dff340d', '9c1deea8-4956-4d05-8e21-25965ce458ae', '79a9d6e3-238d-49ad-9f65-b7505edae1d8', 10, true);
