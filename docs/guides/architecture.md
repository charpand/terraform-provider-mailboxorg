---
page_title: "Architecture"
subcategory: ""
description: |-
  How the provider talks to mailbox.org.
---

# Architecture

The provider is a thin layer over the mailbox.org
[JSON-RPC API](https://api.mailbox.org/v1/doc/methods/index.html). It speaks
Terraform plugin protocol 6.

- A client, independent of Terraform, handles authentication, retries and the
  decoding of responses.
- Each data source calls one API method.

## Sessions

With a username and password, the provider logs in on the first request and
shares that session between concurrent requests. If a read finds the session
invalid, it logs in again once and repeats the read. With an API key there is no
login; the key is sent with every request.

Each provider block, including each alias, has its own client and session.

## Requests

Reads can be repeated, so temporary failures are retried. Requests that change
something are sent once. If such a request gets no usable answer, the client
reports that the outcome is unknown instead of sending it again.

Redirects are not followed, because that would send the credentials to another
address.

## Logging

With `TF_LOG=DEBUG` the provider logs the method, attempt, HTTP status, error
code and duration of each request. It does not log parameters or credentials.
