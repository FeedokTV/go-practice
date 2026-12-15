CREATE TABLE IF NOT EXISTS orders (
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    total_dollars INT NOT NULL,
    total_cents INT NOT NULL,
    created_at TIMESTAMPTZ DEFAULT NOW()
);
