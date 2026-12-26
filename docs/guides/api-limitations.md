---
page_title: "API behaviour and limitations"
subcategory: ""
description: |-
  How the mailbox.org API behaves, what it does not offer, and what has been verified.
---

# API behaviour and limitations

"Observed" means seen against the live API. "Documentation only" means taken from
the [method reference](https://api.mailbox.org/v1/doc/methods/index.html) and
not tried.

## Errors

| Behaviour | Status |
|---|---|
| There is no general "not found" error. An unknown domain and a domain the login may not manage both return error 8. | Observed |
| `mail.get` reports an unknown address as error 6, a generic database error, and an address of someone else as error 8. | Observed |
| Error messages are localised. The provider only acts on the numeric code. | Observed |

## Searching

With `query`, `mailboxorg_mails` searches within the scope of the login. A
customer login finds addresses across its domains; a reseller login finds none,
so use `domain` there. (Observed)

## Retries

Reads and the login are retried after temporary failures. Requests that change
something are never sent again, because the first one may have been carried out.
mailbox.org documents no rate limits.

## Not offered by the API

The public method reference has no method for the following. This describes the
reviewed reference, not proof that no unpublished method exists.

- Permissions on shared mailboxes (Read, Send As, Send on Behalf)
- Sieve rules and mail filters
- Members of mailing lists
- MFA enrolment
