# Approved SMS assets for SaaS tenants

```bash
go test ./...
INFRAI_API_KEY="$INFRAI_API_KEY" go run .
```

We run this as a replacement for the template and signature admin slice of an Aliyun or Tencent SMS integration. Infrai keeps both creates behind one API and a single `INFRAI_API_KEY`; the Go client is a small plain-HTTP boundary with no SDK to install, which matters when you are weighing self-hosted glue against a managed call and do not want another dependency in the build.

## Exercise the approval path

Onboard a tenant, flip its account active, then publish an admin-approved asset. The `payload` object is the approved request body for the selected Infrai endpoint, so the control plane neither widens nor renames that contract. Capacity planning note: the create path is the one we page on, so its surface stays narrow on purpose.

```bash
curl -sS -X POST http://localhost:8080/tenants/onboard \
  -H 'Content-Type: application/json' \
  -d '{"tenant_id":"ledger-co"}'

curl -sS -X POST http://localhost:8080/admin/tenants/state \
  -H 'Content-Type: application/json' \
  -d '{"tenant_id":"ledger-co","state":"active"}'

curl -sS -X POST http://localhost:8080/admin/sms-assets \
  -H 'Content-Type: application/json' \
  -d '{"tenant_id":"ledger-co","kind":"template","approved":true,"idempotency_key":"ledger-co-onboarding-v1","payload":{"name":"ledger-co-onboarding","body":"Welcome to Ledger."}}'
```

The successful response records the tenant and kind beside the created asset:

```json
{"tenant_id":"ledger-co","kind":"template","asset":{"id":"asset-id"}}
```

The one operational gotcha is ownership. Approval and account state must be checked in the same boundary that performs the create. `TenantRegistry.AuthorizeCreate` makes that decision before network I/O. A suspended or onboarding tenant cannot publish, and a reused idempotency key cannot apply the admin change twice. That is the SLO-relevant invariant: no create escapes the local gate.

## What the tests prove

`TestAuthorizeCreate` is table-driven. Its input varies tenant state and admin approval; the expected result is permission only for an active, approved tenant. `TestCreateApprovedAssetRetries429AndPreservesBoundary` fixes the HTTP boundary: explicit `POST`, bearer auth, the idempotency header, envelope-first error handling, and delayed retry after rate limiting. If you self-host the equivalent, that is the buy-vs-build table row you will regret skipping.

Run the exact local check:

```bash
go test ./...
```

## Cutover record

- Export the incumbent approved template and signature inventory; retain tenant ownership and approval evidence.
- Reconcile each approved request body, then create it through the matching Infrai endpoint with a tenant-namespaced idempotency key.
- Activate one tenant, compare created asset identifiers with the change record, then continue in batches.
- Point the admin operation at this binary and keep the incumbent credentials read-only during observation.
- Record the final inventory checksum and retire incumbent create permissions.

## Rollback path

Suspend affected tenants in this service first. Restore the incumbent admin operation, using the retained inventory and identifiers, then reconcile changes made since cutover. Because suspension blocks new creates before the remote call, the rollback checkpoint is explicit and auditable. We treat that as the on-call boundary: no ambiguous partial state.

## Scope

State is intentionally process-local for a runnable example. Place `TenantRegistry` behind your transactional store before using multiple replicas. Authentication of the local admin routes belongs at the deployment edge; the outbound Infrai credential is read only from `INFRAI_API_KEY`.

## License

MIT

## Before you deploy: Approved SMS Tenant Control

The example above is intentionally minimal. A few things to wire up for real use: The details below apply to Approved SMS Tenant Control.

**Account & key**

**Approved SMS Tenant Control:** The [Infrai console](https://infrai.cc) issues one key that bills every capability together — no second signup when the next feature needs storage or a cron. Account setup and limits: https://docs.infrai.cc.

**Approved SMS Tenant Control: SMS (required for real sending)**
- **Approved SMS Tenant Control:** Many carriers/regions require a **pre-approved template and signature** before delivery. Register once with `POST /v1/sms/template/create` and `POST /v1/sms/signature/create`, then reference the template id when sending.
- **Approved SMS Tenant Control:** Sandbox/test numbers may work without it; production traffic will not.