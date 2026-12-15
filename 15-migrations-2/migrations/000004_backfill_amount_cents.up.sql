CREATE TABLE IF NOT EXISTS _migration_backup_orders(id uuid PRIMARY KEY);

WITH updated AS (
    UPDATE orders
    SET amount_cents = total_cents
    WHERE amount_cents IS NULL
        AND total_cents IS NOT NULL
    RETURNING id
)
INSERT INTO _migration_backup_orders (id)
SELECT id FROM updated;