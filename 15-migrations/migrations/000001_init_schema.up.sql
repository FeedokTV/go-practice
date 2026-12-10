CREATE TABLE IF NOT EXISTS accounts (
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    balance BIGINT NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS jobs (
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    current_status varchar(9) DEFAULT 'pending'
);