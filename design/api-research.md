# Mailbox.org API research

Research record for [issue #48](https://github.com/charpand/terraform-provider-mailboxorg/issues/48).

## Status and evidence

This is a partial research record, not a completion of the live-verification
issue. It separates the published method reference from observations already
recorded in this repository. No new API login or mutation was performed for
this note: no mailbox.org credentials or authorized disposable objects were
provided.

The [API method reference](https://api.mailbox.org/v1/doc/methods/index.html)
was reviewed on 2026-12-25. Issue #48 records that its reference review was on
2026-12-24; no archived copy is available here to compare the two revisions.
Access levels, input fields, and return types below are what the reference
publishes, not tested permission claims. A return type such as `array` does not
describe the fields or nesting of the returned objects. `Not stated` means the
reference did not provide the information consistently. For some methods, the
reference describes a required email-address string but leaves its parameter
name blank; this note does not infer a name.

The access-level labels are those used by the reference: `admin`, `reseller`,
`account`, `domain`, and `mail`. A combined label means the method is listed for
each of those levels; it does not mean each level was tested.

## Method inventory

### Accounts

| Method | Published access | Published request fields | Published return | Live login / error evidence |
|---|---|---|---|---|
| `account.add` | reseller | Required: `account`, `password`, `plan`. Optional: `tarifflimits`, memo, contact fields, company and VAT fields, main/payment address fields, `max_mailinglist`, `language`. | `array` (same as `account.get`) | None in this record. |
| `account.get` | admin, reseller, account | Required: `account`. | `array` | None in this record. |
| `account.set` | admin, reseller | Required: `account`. Optional: password and telephone password, plan, memo, contact/address fields, company, `bank_iban`, `bank_bic`, `bank_account_owner`, `payment_type`, VAT and contract fields, `max_mailinglist`, `tarifflimits`, `salutation`, `mail_forwarding`, `language`. No bank values were used or recorded. | `array` | None in this record. |
| `account.del` | admin, reseller | Required: `account`. The reference says deletion is recursive and removes domains and mail addresses. | `boolean` | None in this record; destructive behavior was not tested. |
| `account.list` | Not stated | The page contains `query` and `extended_results` entries, but the method section is an incomplete placeholder. | Not stated consistently; no usable response schema is published. | None in this record. |
| `account.invoice.get` | Not stated | Required: `account`, `token`; optional `type`. | `array` | None in this record. |
| `account.invoice.list` | admin, reseller, account | Required: `account`. | `array` | None in this record. |
| `account.capabilities.get` | admin, reseller, account | Required: `account`. | `object` | None in this record. |
| `account.capabilities.set` | admin, reseller, account | Required: `account`, `capabilities`; optional `exceptions`. The reference describes a partial map of capability intent and says materialization to mailboxes is asynchronous. | `boolean` | None in this record. |

### Domains

| Method | Published access | Published request fields | Published return | Live login / error evidence |
|---|---|---|---|---|
| `domain.add` | admin, reseller, account | Required: `account`, `domain`, `password`, and one of `context_id` or `create_new_context_id`; optional `memo`. | `array` (same as `domain.get`) | No new live call. Error `218` is documented with `data.host` and `data.txt`; whether it leaves server state unchanged or returns a stable TXT value is unverified. |
| `domain.get` | admin, reseller, account, domain | Required: `domain`. | `array` | The README records a successful lookup with a login that manages the domain and error `8` for an unknown or unmanageable domain; these cases are not distinguished. |
| `domain.list` | admin, reseller, account | Required: `account`; optional `filter`. | `array` | None in this record. |
| `domain.set` | admin, reseller, account, domain | Required: `domain`; optional `password`, `context_id`, `create_new_context_id`, `memo`. | `array` | None in this record. |
| `domain.del` | admin, reseller, account | Required: `account`, `domain`. | `boolean` | None in this record; destructive behavior was not tested. |
| `domain.validate.spf` | admin, reseller, account, domain | Required: `domain`. | `array` | None in this record. |
| `domain.deletelist.search` | admin, account, domain | Required: `domain`. | `array` | None in this record. |
| `domain.deletelist.delete` | admin, account, domain | Required email string; the parameter name is blank in the reference. | `boolean` | None in this record; destructive behavior was not tested. |

### Mailboxes and mail methods

| Method | Published access | Published request fields | Published return | Live login / error evidence |
|---|---|---|---|---|
| `mail.add` | admin, reseller, account, domain | Required: email-address string (name omitted in reference), `password` or `password_hash`, `plan`, `first_name`, `last_name`, `inboxsave`, `forwards`. Optional: reset requirement, quotas, memo, `allow_nets`, `catchall`, context creation, profile fields, `recover`, `skip_welcome_mail`, `uid_extern`, `language`, `evac_force_activation`. | `array` | None in this record. The reference says `catchall=true` requires an address beginning with `@`, at least one forward, and `inboxsave=false`; this is documented behavior, not live verification. |
| `mail.get` | admin, reseller, account, domain, mail | Required email-address string (name omitted); optional `include_quota_usage`. | `array` | The README records error `6` for an unknown address and error `8` for an address the login may not manage. The exact login level was not recorded. |
| `mail.list` | admin, reseller, account, domain | Optional `domain` or `query`; optional `details`, `page_size`, `page`, `sort_field`, `sort_order`. Query searches addresses and first/last names; `%` is the documented wildcard. With pagination, the reference describes `totalHits`, `totalPages`, and `results`. | `array` (pagination changes the response shape) | The README records a customer login finding addresses across its domains with `query`, a reseller login finding none with `query`, and a reseller login listing addresses when `domain` is specified. |
| `mail.set` | admin, reseller, account, domain, mail | Required email-address string (name omitted). Optional password/hash, plan, quota, name/profile fields, `inboxsave`, `forwards`, `aliases`, `active`, memo, network, external UID, language, and deletion date. | `array` | None in this record. The reference says `aliases=[]` clears aliases and omitting `aliases` leaves them unchanged. Equivalent `forwards` replacement/omission semantics are not stated. |
| `mail.del` | admin, reseller, account, domain | Required email-address string (name omitted); optional `mailarchive_rule` and `mailarchive_transfer_address`. The documented rules are `purge` or `transfer`. | `boolean` | None in this record; deletion and address-retention behavior were not tested. |
| `mail.externaluid` | admin, reseller, account, domain, mail | Required: `account`, `uid_extern`. | `array` | None in this record. |
| `mail.apppassword.add` | admin, reseller, account, domain, mail | Required email-address string (name omitted), `memo`; optional `imap_allowed`, `smtp_allowed`, `extended_result`. The extended result includes `id`, `pass`, and protocol flags. | `string` or `array` | None in this record. No generated password was obtained or recorded. |
| `mail.apppassword.list` | admin, reseller, account, domain, mail | Required email-address string (name omitted). | `array` | None in this record. |
| `mail.apppassword.del` | admin, reseller, account, domain, mail | Required: `id`. | `boolean` | None in this record; destructive behavior was not tested. |
| `mail.spamprotect.get` | admin, reseller, account, domain, mail | Required email-address string (name omitted). | `array` | None in this record. |
| `mail.spamprotect.set` | admin, reseller, account, domain, mail | Required email-address string (name omitted), `greylist`, `smtp_plausibility`, `rbl`, `bypass_banned_checks`, `tag2level`, `killevel`, `route_to`. | `array` | None in this record. |
| `mail.vacation.get` | mail | Required email-address string (name omitted). | `array` | None in this record. |
| `mail.vacation.set` | mail | Required email-address string (name omitted), `subject`, `start_date`, `end_date`; optional `body`, `additional_mail_addresses`. | `array` | None in this record. |
| `mail.vacation.delete` | mail | Required email-address string (name omitted). | `array` | None in this record; destructive behavior was not tested. |
| `mail.capabilities.get` | admin, reseller, account, domain | Required mailbox string (name omitted). | `object` | None in this record. The reference describes intent/effective state and source/support information. |
| `mail.capabilities.set` | admin, reseller, account, domain | Required mailbox string (name omitted), `capabilities` object. The listed capability names include spam protection, blacklist, backup/recovery, OTP, and SMS password reset. | `boolean` | None in this record. |
| `mail.backup.list` | admin, reseller, account, domain, mail | Required email-address string (name omitted). | `array` | None in this record. |
| `mail.backup.import` | admin, reseller, account, domain, mail | Required email-address string (name omitted), `id`, `time`, `filter`. | `array` | None in this record; import behavior was not tested. |
| `mail.passwordreset.listmethods` | Not stated | Required email-address string (name omitted). | `array` | None in this record. |
| `mail.passwordreset.sendsms` | Not stated | Required email-address string (name omitted), `cell_phone`; optional `expire_in_minutes`. | `boolean` | None in this record; no password-reset action was performed. |
| `mail.passwordreset.setpassword` | Not stated | Required email-address string (name omitted), `token`, `password`. | `boolean` | None in this record; no password-reset action was performed. |
| `mail.register` | Not stated | Required `token`, email-address string (name omitted), `password`, `first_name`, `last_name`; optional `alternate_mail`, `lang`. | `boolean` | None in this record. |

`mail.blacklist.add`, `mail.blacklist.del`, and `mail.blacklist.list` are
intentionally not repeated here: issue #48 says their verification belongs to
[#35](https://github.com/charpand/terraform-provider-mailboxorg/issues/35).

### Groups, mailing lists, contexts, and capabilities

| Method | Published access | Published request fields | Published return | Live login / error evidence |
|---|---|---|---|---|
| `group.add` | admin, reseller, account | Required: `name`, `display_name`; optional `account` (required at admin/reseller level), `mail_addresses_to_add`. | `boolean` | None in this record. The reference says the user account needs an OX account prepared by Heinlein DEV. |
| `group.get` | admin, reseller, account | Required: `group_id`; optional `account` (required at admin/reseller level). | `array` | None in this record; item fields not documented. The same OX prerequisite is documented. |
| `group.list` | admin, reseller, account | Optional `account` (required at admin/reseller level). | `array` | None in this record; item fields not documented. The same OX prerequisite is documented. |
| `group.set` | admin, reseller, account | Required: `group_id`, `display_name`; optional `account`, `mail_addresses_to_add`, `mail_addresses_to_remove`. | `boolean` | None in this record. The same OX prerequisite is documented. |
| `group.del` | admin, reseller, account | Required: `group_id`; optional `account` (required at admin/reseller level). | `boolean` | None in this record; destructive behavior was not tested. The same OX prerequisite is documented. |
| `mailinglist.add` | admin, account | Required: `mailinglist`, `password`, `account`; optional `adminmail`. | `boolean` | None in this record. |
| `mailinglist.get` | admin, account | Required: `mailinglist`, `account`. | `array` | None in this record; item fields not documented. |
| `mailinglist.list` | admin, account | Required: `account`. | `array` | None in this record; item fields not documented. |
| `mailinglist.set` | admin, account | Required: `mailinglist`, `account`; optional `password`, `adminmail`. | `boolean` | None in this record. |
| `mailinglist.del` | admin, account | Required: `mailinglist`, `account`. | `boolean` | None in this record; destructive behavior was not tested. |
| `context.list` | admin, reseller, account | Required: `account`. | `array` | None in this record; item fields not documented. |

## Documented errors and repository observations

The method reference documents some API-wide errors but does not provide a
complete error table or a per-method error contract:

| Code | Published meaning |
|---|---|
| `218` | Domain TXT validation information; `data` contains the TXT record `host` and `txt`. |
| `253` | Invalid session. |
| `398` | Tariff downgrade blocked; reasons are provided. |
| `488` | Two-factor authentication is active; use an API key. |
| `493` | API key rejected. |
| `494` | API-key authentication temporarily unavailable. |

The README also records the existing provider observations for `domain.get`,
`mail.get`, and `mail.list` shown above. These notes do not add a new observation
or resolve the API's general errors. Error wording may be localized; the
provider uses the numeric code.

The reference does not document rate limits, `Retry-After`, mutation
idempotency, or password policy. A review of this method index found no method
for shared-mailbox permissions (Read, Send As, or Send on Behalf), Sieve/mail
filters, mailing-list members, or MFA enrollment. It documents the `@`
catch-all creation option but no wildcard-alias method. These are statements
about the reviewed public method index, not proof that no private or unpublished
API exists.

## Issue #48 questions

| Question | Finding or remaining gap |
|---|---|
| Which error separates a missing object from an object the login cannot manage? Can a list prove absence? | **Unresolved.** The README records `domain.get` error `8` for both unknown and unmanageable domains. `mail.get` has existing error `6`/`8` observations, but other object types and list-absence semantics have not been tested. |
| What are rate-limit status, error, and headers? | **Unresolved.** Rate limits and `Retry-After` are not documented, and no controlled live test was run. |
| Are mutations idempotent, and what password policy is enforced? | **Unresolved.** Neither behavior is documented; no live probe was run. Do not infer safety to replay mutations or password acceptance rules. |
| What are the shapes of `account.list`, `account.get`, `group.*`, and `mailinglist.*`? | **Partially documented.** `account.get` is an `array`; group get/list and mailing-list get/list are also typed `array`, but the reference does not define item fields. `account.list` is an incomplete placeholder without a usable return schema. No live response fixtures are available. |
| Does `*.add` report an existing account or domain distinctly? | **Unresolved.** No duplicate create was attempted; doing so without disposable objects would be unsafe. |
| Does `domain.add` error `218` leave the server unchanged, and is its TXT value stable between attempts? | **Partially documented.** The reference documents `data.host` and `data.txt`; state changes and value stability are **unresolved** because no live mutation was attempted. |
| How do `forwards` and `aliases` behave when replaced, omitted, or set to `[]`? | **Partially documented.** For `mail.set`, the reference says `aliases=[]` clears the list and omission leaves it unchanged. It does not specify the equivalent replacement/omission rules for `forwards`; runtime behavior for both arrays remains unverified. |
| How do catch-all addresses appear in reads, how are they updated, and which address wins? | **Partially documented.** `mail.add` documents the `catchall` creation parameter and its constraints; `mail.set` has no `catchall` parameter. Read representation, update path, and address precedence are **unresolved**. |
| Are wildcard forms such as `*@example.com` accepted? | **Partially documented.** `mail.list.query` documents `%` as a wildcard. The reference does not establish whether `*` forms are accepted by any method. |
| Does a forward-only address require or consume a paid plan? | **Unresolved.** `mail.add` says an address can be used as a forwarding address, but the reference does not state plan or quota requirements and none were tested. |
| How long is a deleted address unavailable, and what does `mail.add` return for it? | **Unresolved.** The reference describes a `recover` option for recently deleted addresses but gives no retention interval or tested re-add result. |
| Which objects require an OX account prepared by Heinlein? | **Documented for groups only.** The `group.*` descriptions state that the user account needs a corresponding OX account prepared by Heinlein DEV. No broader requirement is inferred here. |

## Safe verification prerequisites

To complete the unresolved live checks, use credentials for the relevant login
levels and explicitly authorized disposable accounts, domains, mailboxes,
groups, and mailing lists. Record only the login level, sanitized request
parameter names, response types/shapes, numeric API errors, and cleanup result.
Do not store credentials, session IDs, API keys, passwords, bank details,
request values containing personal data, or third-party data. Never retry a
mutation automatically; if its outcome is uncertain, inspect state before
deciding whether a new request is safe. Confirm cleanup of every disposable
object before marking the live portion of #48 complete.