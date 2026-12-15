ALTER TABLE orders ALTER COLUMN amount_cents SET NOT NULL;

ALTER TABLE orders DROP COLUMN total_cents;