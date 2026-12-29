# FLAIS Console

FLAIS Console is a Go service for managing teams and deployment permissions.
It currently provides public probes, optional Entra user synchronization and
[OIDC sign-in](DEVELOPMENT.md#browser-sign-in) with embedded Cedar policies.

## Run locally

Install [mise](https://mise.jdx.dev/), review [the project setup](mise/), then run

```sh
mise trust
mise install
mise run dev
```

With `DATABASE_URL` unset, no database or cloud credentials are needed.
Check [health](http://127.0.0.1:8080/healthz) and
[readiness](http://127.0.0.1:8080/readyz). Press Ctrl+C to stop the server.

To run with local PostgreSQL, start Docker and use `mise run dev:db`.

## Entra user sync

Sync is off by default. Enabled direct members of `flais-developers`, including
guests, get access. Only those also directly in `flais-administrators` get admin
rights. Nested groups are ignored. A successful sync deletes users who are
disabled or removed from the developer group. Returning users get a new local
UUID. Removing only admin membership keeps the developer account.

Apply Goose migration 00003 before enabling sync. It permanently deletes
inactive accounts, including profiles never activated by sync.

Federate a dedicated worker
identity with the Kubernetes service account using the cluster OIDC issuer,
subject `system:serviceaccount:<namespace>:<service-account>` and audience
`api://AzureADTokenExchange`. Annotate the account with
`azure.workload.identity/client-id` and label the pod
`azure.workload.identity/use: "true"` for token projection. Keep deployment
and web sign-in identities separate. Supply the following environment
values, including those injected by the workload identity webhook.

```dotenv
USERSYNC_ENABLED=true
USERSYNC_INTERVAL=5m
USERSYNC_DEVELOPERS_GROUP_ID=<developer-group-object-uuid>
USERSYNC_ADMINISTRATORS_GROUP_ID=<administrator-group-object-uuid>
AZURE_TENANT_ID=<tenant-uuid>
AZURE_CLIENT_ID=<worker-client-uuid>
AZURE_FEDERATED_TOKEN_FILE=<projected-token-path>
DATABASE_URL=<postgresql-url>
```

Request admin consent for tenant-wide Graph application permissions
[`GroupMember.ReadBasic.All`](https://learn.microsoft.com/en-us/graph/api/group-list-members?view=graph-rest-1.0)
where available and [`User.Read.All`](https://learn.microsoft.com/en-us/graph/api/user-get?view=graph-rest-1.0).
Group IDs limit requests only. Verify direct members and explicit boolean
`accountEnabled` values in a controlled tenant before rollout. If either read
is unavailable, pause rollout and review consent. Avoid directory-wide
`Directory.Read.All`, write or account enable/disable permissions.

The worker runs on startup and waits the configured interval between runs.
Use a session-affine PostgreSQL connection for advisory locking. Check for a
`user sync` log with `result=success` and verify the expected counts.

```sql
SELECT tenant_id, last_success_at, developer_count FROM public.user_sync_state;
SELECT tenant_id, count(*) AS developers,
       count(*) FILTER (WHERE is_admin) AS administrators
FROM public.users GROUP BY tenant_id;
```

Browser sign-in also requires migration 00004. Readiness checks PostgreSQL
connectivity. Monitor snapshot age separately. Failed
runs preserve the last snapshot. On an empty group or large drop alert, check
group IDs, assignments and consent. Correct the source and verify the next
successful run restores access. Local checks use fake Graph responses and
disposable PostgreSQL via `mise run check` and `mise run test-integration`.

## More information

- [Configuration](DEVELOPMENT.md#configuration) and [troubleshooting](DEVELOPMENT.md#troubleshooting)
- [Development and testing](DEVELOPMENT.md) and [database migrations](DEVELOPMENT.md#change-the-schema)
