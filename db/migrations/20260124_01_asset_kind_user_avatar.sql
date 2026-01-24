-- Migration: add asset_kind value 'user_avatar'
-- Note: do NOT wrap this file in BEGIN/COMMIT; the migration runner handles transactions.

DO $$
BEGIN
  -- Safety: only attempt to alter if the enum type exists.
  IF EXISTS (SELECT 1 FROM pg_type WHERE typname = 'asset_kind') THEN
    IF NOT EXISTS (
      SELECT 1
      FROM pg_enum e
      JOIN pg_type t ON t.oid = e.enumtypid
      WHERE t.typname = 'asset_kind'
        AND e.enumlabel = 'user_avatar'
    ) THEN
      ALTER TYPE asset_kind ADD VALUE 'user_avatar';
    END IF;
  END IF;
END $$;

