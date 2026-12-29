SELECT to_regclass('public.users') IS NOT NULL
   AND to_regclass('public.user_sync_state') IS NULL
   AND NOT EXISTS (
       SELECT 1 FROM information_schema.columns
       WHERE table_schema = 'public' AND table_name = 'users'
         AND column_name IN ('active', 'is_admin', 'last_synced_at', 'deactivated_at')
   );
