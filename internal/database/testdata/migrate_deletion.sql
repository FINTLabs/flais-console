SELECT bool_and(s.tenant_id IS NOT NULL) AND bool_or(u.is_admin)
FROM public.users u LEFT JOIN public.user_sync_state s USING (tenant_id);
