# Terraform provider for mailbox.org

[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/charpand/terraform-provider-mailboxorg/badge)](https://scorecard.dev/viewer/?uri=github.com/charpand/terraform-provider-mailboxorg)

A Terraform provider for [mailbox.org](https://mailbox.org), built on the
[JSON-RPC API](https://api.mailbox.org/v1/doc/methods/index.html).

**Status:** pre-release and read-only. See the [changelog](CHANGELOG.md) for what
each release contains.

## Supported

| Type | Name | API method |
|---|---|---|
| Data source | `mailboxorg_domain` | `domain.get` |
| Data source | `mailboxorg_domains` | `domain.list` |
| Data source | `mailboxorg_domain_spf` | `domain.validate.spf` |
| Data source | `mailboxorg_mail` | `mail.get` |
| Data source | `mailboxorg_mails` | `mail.list` |

## Usage

```hcl
terraform {
  required_providers {
    mailboxorg = {
      source = "charpand/mailboxorg"
    }
  }
}

provider "mailboxorg" {
  # or MAILBOXORG_USERNAME / MAILBOXORG_PASSWORD
  username = var.mailboxorg_username
  password = var.mailboxorg_password
}

data "mailboxorg_domain" "example" {
  domain = "example.com"
}
```

| Attribute | Environment variable | Default |
|---|---|---|
| `username` | `MAILBOXORG_USERNAME` | |
| `password` | `MAILBOXORG_PASSWORD` | |
| `api_key` | `MAILBOXORG_API_KEY` | |
| `base_url` | `MAILBOXORG_BASE_URL` | `https://api.mailbox.org/v1/` |
| `timeout` (seconds) | `MAILBOXORG_TIMEOUT` | `60` |
| `max_retries` | `MAILBOXORG_MAX_RETRIES` | `3` |
| `max_retry_wait` (seconds) | `MAILBOXORG_MAX_RETRY_WAIT` | `30` |

Use `api_key` instead of a username and password, for example for accounts with
two-factor authentication; see the [provider documentation](docs/index.md) for
precedence.

The API user decides what can be read: `mailboxorg_domain` only works for
domains the user manages (verified with a login that manages the domain). A
reseller manages accounts, and domains belong to an account, so a login that
does not manage the domain gets API error 8 (see below). Other API errors are
reported unchanged.

## Retries and logging

Reads and the login are sent again after a transport error, HTTP status 429,
502, 503 or 504, or API error 494, with growing delays. A `Retry-After` header
is honoured up to `max_retry_wait`. mailbox.org documents no rate limits.
Requests that change something are never sent again, because the first one may
have been carried out. `timeout` applies to each attempt, so a read against an
unreachable API can take several times as long.

With `TF_LOG=DEBUG` the provider logs the method, attempt, HTTP status, error
code and duration of every request, without parameters or credentials.

## Multiple logins

A reseller manages accounts, and each account manages its own domains and
mailboxes, so you may need more than one login in a single configuration and
state. Use provider aliases, each with credentials of its own, and select one
per resource or data source with `provider`:

```hcl
provider "mailboxorg" {
  alias    = "reseller"
  username = var.reseller_username
  password = var.reseller_password
}

provider "mailboxorg" {
  alias    = "account"
  username = var.account_username
  password = var.account_password
}

data "mailboxorg_domain" "example" {
  provider = mailboxorg.account
  domain   = "example.com"
}
```

- `MAILBOXORG_USERNAME` and `MAILBOXORG_PASSWORD` only apply to a provider block
  that does not set `username`/`password` itself. With several logins, set the
  credentials per alias, for example from `sensitive` variables.
- Every alias is a separate configured provider with its own client and its own
  mailbox.org session, so the logins do not interfere with each other.
- A module that needs a non-default login declares `configuration_aliases` and
  receives the provider from its caller (`providers = { mailboxorg.account = mailboxorg.account }`).
- Terraform cannot create providers dynamically with `for_each`; every login
  needs its own provider block (OpenTofu 1.9+ supports `for_each` on providers).
- Saved plan files keep the values of ordinary variables, also `sensitive`
  ones. Declare password variables `ephemeral = true` (Terraform 1.10+,
  OpenTofu 1.11+) and do not commit passwords in `.tfvars` files.

## Known limitations

- The API has no "not found" error: an unknown domain and a domain the account
  may not manage both return error 8 ("no permission"). The data source reports
  this as "Domain not found or not manageable".
- `mailboxorg_mails` with `query` searches within the scope of the login: verified
  with a customer login (finds the addresses across its domains) and a reseller
  login (finds none). Use `domain` to list addresses with a reseller login.
- An unknown mail address is reported by `mail.get` as error 6 (a generic
  database problem, with the detail `could not resolve mail_dn for <address>`),
  a domain or address of someone else as error 8. `mailboxorg_mail` reports both
  as "not found or not manageable" and shows the API's own message.
- API error messages are localised by mailbox.org (German on German accounts);
  the provider only ever acts on the numeric error code.
- Values of `domain.get` are returned as text, as the API returns them (for
  example `status` is `registriert`).

## Development

```sh
make bootstrap   # go mod tidy
make all         # format, lint, test, docs, validate
```

The data sources are tested with Terraform and OpenTofu 1.10 and later.
Resources with passwords will need 1.11 or later; see
[write-only secrets](design/write-only-secrets.md). To test one version, run
`./scripts/test-compat opentofu 1.13.13`.

Unit tests need no credentials: they run against a fake JSON-RPC server
(`internal/testutils`) and require a `terraform` binary on `PATH`.
Releases are cut by pushing a `v*` tag; CI builds and signs them with GoReleaser.

Licensed under the MIT License.
