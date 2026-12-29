SELECT count(*) FILTER (WHERE NOT active) > 0
   AND count(*) FILTER (WHERE active AND is_admin) > 0
   AND bool_and(u.active = (s.tenant_id IS NOT NULL))
   AND bool_and(u.last_synced_at IS NOT DISTINCT FROM s.last_success_at)
   AND bool_and(u.deactivated_at IS NULL)
FROM public.users u LEFT JOIN public.user_sync_state s USING (tenant_id);
