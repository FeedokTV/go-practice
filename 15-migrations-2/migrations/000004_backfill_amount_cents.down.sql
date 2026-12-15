UPDATE orders
SET amount_cents = NULL
WHERE id IN (SELECT id FROM _migration_backup_orders);

DROP TABLE IF EXISTS _migration_backup_orders;