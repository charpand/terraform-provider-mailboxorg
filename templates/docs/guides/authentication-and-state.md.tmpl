---
page_title: "Authentication, secrets and state"
subcategory: ""
description: |-
  How to pass credentials to the provider and what ends up in state and plan files.
---

# Authentication, secrets and state

The [provider page](../index.md) lists every attribute and environment variable.

## Passing credentials

Use either a username and password or an API key. Accounts with two-factor
authentication need an API key.

Set credentials through environment variables (`MAILBOXORG_USERNAME` and
`MAILBOXORG_PASSWORD`, or `MAILBOXORG_API_KEY`) or through variables declared
`ephemeral = true` (Terraform 1.10 or later, OpenTofu 1.11 or later):

```hcl
variable "mailboxorg_api_key" {
  type      = string
  sensitive = true
  ephemeral = true
}

provider "mailboxorg" {
  api_key = var.mailboxorg_api_key
}
```

Do not commit credentials in `.tf` or `.tfvars` files.

## What is stored

- **Saved plan files** keep the values of ordinary variables, also `sensitive`
  ones. Ephemeral variables are not kept.
- **State and plan files** contain the results of data sources. These can hold
  personal data such as names and mail addresses, so protect both files and
  restrict access to the state backend.

## Several logins

A reseller manages accounts, and each account manages its own domains and
mailboxes. Declare one provider alias per login and select it with `provider`:

```hcl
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

`MAILBOXORG_USERNAME` and `MAILBOXORG_PASSWORD` only apply to a provider block
that does not set `username` or `password` itself.
