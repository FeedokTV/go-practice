CREATE TABLE IF NOT EXISTS accounts (
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    balance INT NOT NULL DEFAULT 0,
    cents int NOT NULL DEFAULT 0,
    updated_at timestamptz NOT NULL DEFAULT(NOW())
);

CREATE TABLE IF NOT EXISTS processed_events(
    id uuid PRIMARY KEY, 
    account_id uuid NOT NULL,
    amount int NOT NULL,
    cents int NOT NULL,
    sended_at timestamptz NOT NULL,

    CONSTRAINT fk_account_id
        FOREIGN KEY (account_id) REFERENCES accounts(id)
);

INSERT INTO accounts(id) VALUES ('6ec2ddb2-fa76-47b1-8eeb-c5d212e85c26');