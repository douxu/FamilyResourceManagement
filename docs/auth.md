# Authentication and Family Isolation

## Model

The API uses opaque Bearer tokens:

```text
Authorization: Bearer frm_...
```

Only the SHA-256 hash is stored. The plaintext token is printed once by
`frmctl bootstrap` and cannot be recovered.

| Table | Purpose |
| --- | --- |
| `families` | Household boundary |
| `users` | User belonging to one family |
| `api_tokens` | Token hash, prefix, family/user, revocation |
| `items.family_id` | Ownership used by every item query |

Existing items are assigned to the synthetic `legacy` family by migration
`002_family_access_control.sql`. `frmctl bootstrap --claim-legacy` moves them
to a new family.

## Bootstrap

Build and run the CLI locally:

```bash
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/frmctl ./cmd/frmctl

./bin/frmctl bootstrap \
  --db ./frm-data/family.db \
  --family "我的家" \
  --user "zhuzhu" \
  --claim-legacy
```

Example output:

```text
Family ID: ...
User ID:   ...
Token ID:  ...
Legacy items claimed: 0
Token:     frm_...
Store this token securely; it is shown only once.
```

Store the token in the OpenCode environment as `FRM_API_TOKEN`. Do not put it
in configuration files or commit it.

With the Docker image:

```bash
docker compose exec frm /app/frmctl bootstrap \
  --db /data/family.db \
  --family "我的家" \
  --user "zhuzhu" \
  --claim-legacy
```

## Revoke a token

```bash
./bin/frmctl token revoke \
  --db ./frm-data/family.db \
  --id <token-id>
```

or:

```bash
docker compose exec frm /app/frmctl token revoke \
  --db /data/family.db \
  --id <token-id>
```

Revocation takes effect on the next request. Health checks stay public; all
`/api/v1/items` requests require a valid token and return `401 UNAUTHORIZED`
when it is missing, invalid or revoked.

## Migration and rollback

1. Back up `frm-data/family.db`.
2. Start the new Go binary/image; migration 002 runs automatically.
3. Run `frmctl bootstrap` and save the token.
4. Update API clients and OpenCode before relying on the new version.

Migration 002 is additive: it creates tables/columns and a `legacy` family.
Rolling back to an older binary keeps the data but removes authentication, so
only use an old binary in a trusted development environment.
