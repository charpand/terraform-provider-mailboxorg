---
page_title: "Terraform and OpenTofu compatibility"
subcategory: ""
description: |-
  Which Terraform and OpenTofu versions the provider is tested with.
---

# Terraform and OpenTofu compatibility

The data sources work with Terraform and OpenTofu 1.10 and later. The tests run
on these versions:

| Client | Versions |
|---|---|
| Terraform | 1.10, 1.11, 1.16, 1.17 |
| OpenTofu | 1.10, 1.11, 1.12, 1.13 |

Versions before 1.10 are not tested.

## Secrets

Planned resources that take a password will use write-only attributes, which
need Terraform 1.11 or OpenTofu 1.11 or later.

Declaring a variable `ephemeral = true`, which keeps it out of saved plan files,
needs Terraform 1.10 or OpenTofu 1.11 or later.
