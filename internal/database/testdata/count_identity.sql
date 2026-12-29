SELECT count(*) FROM public.users WHERE tenant_id=$1 AND object_id=$2;
