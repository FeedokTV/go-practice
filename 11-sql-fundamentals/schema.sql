CREATE TABLE IF NOT EXISTS users(
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    username varchar(250) NOT NULL,
    password_hash varchar(500) NOT NULL
);

CREATE TABLE IF NOT EXISTS orders (
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    user_id uuid NOT NULL,
    price numeric NOT NULL,
    items int NOT NULL,
    is_delivered bool NOT NULL DEFAULT(FALSE),
    created_at timestamptz NOT NULL DEFAULT(NOW()),

    CONSTRAINT fk_orders_user
        FOREIGN KEY (user_id) REFERENCES users(id)
);

CREATE TABLE IF NOT EXISTS payments(
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    user_id uuid NOT NULL,
    order_id uuid NOT NULL,
    fee numeric NOT NULL,
    is_successfull bool NOT NULL,

    CONSTRAINT fk_payments_user
        FOREIGN KEY (user_id) REFERENCES users(id),
    
    CONSTRAINT fk_payments_orders
        FOREIGN KEY (order_id) REFERENCES orders(id)
);