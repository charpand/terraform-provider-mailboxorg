# Write-only secrets

Decision for every resource that takes a password or a password hash
([#49](https://github.com/charpand/terraform-provider-mailboxorg/issues/49)).

## Supported versions

| Client | Resources with a secret | Data sources | Tested in CI |
|---|---|---|---|
| Terraform | 1.11 or later | also older | 1.10 (refusal), 1.11, 1.16, 1.17 |
| OpenTofu | 1.11 or later | also older | 1.10 (refusal), 1.11, 1.12, 1.13 |

"Older" is tested down to 1.10 only. OpenTofu 1.11 is in the list because it is
the first version with write-only attributes, not because it is still maintained.

## Rules for resources

1. Name the attribute `<secret>_wo`: `Optional`, `Sensitive`, `WriteOnly`, never
   `Computed`. A password hash is a secret too: `password_hash` becomes
   `password_hash_wo` with `password_hash_wo_version` and follows the same rules.
2. Pair it with `<secret>_wo_version` (optional number, kept in state) and call
   `requireSecretVersion` in `ValidateConfig`.
3. Read the secret from `req.Config`; it is null in the plan and the state.
4. On create, send it whenever it is configured. If the API requires it, fail
   before any request when it is missing.
5. On update, send it only when `secretVersionChanged` says so. A new value
   without a new version does nothing.
6. After an import the first apply records the version and sends nothing. To set
   the password, change the number in a later apply.
7. If sending fails, do not store the new version. The next apply then tries
   again, which is a decision of the user and not an automatic replay.
8. Never put the secret in a diagnostic or log, including an API error text that
   echoes it.

`internal/provider/writeonly_test.go` shows these rules on a test-only resource.

## What the provider cannot prevent

Write-only keeps a value out of the state, not out of every file. Verified by
`TestWriteOnlyValueInPlanAndStateFiles` on the versions above from 1.11:

| Source of the value | In the saved plan file | In the state |
|---|---|---|
| Ephemeral variable | no | no |
| Ordinary variable, also when `sensitive` | **yes** | no |
| Literal in the configuration | **yes** | no |

So documentation and examples pass secrets through `ephemeral = true` variables
or ephemeral resources. A provider cannot see where a value came from, so it
cannot enforce this.
