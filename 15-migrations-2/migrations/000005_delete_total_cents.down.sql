ALTER TABLE orders ADD COLUMN total_cents INT NULL;

UPDATE orders 
SET total_cents = amount_cents;

ALTER TABLE orders ALTER COLUMN total_cents SET NOT NULL;