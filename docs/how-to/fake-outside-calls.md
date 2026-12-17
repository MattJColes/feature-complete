---
description: Answer a service's HTTP requests inside a run with a committed YAML file and trace a refused call.
---

# Fake Outside Calls

Give a payment API a predictable answer inside the
[sandbox](../reference/glossary.md#sandbox). The
[gateway](../reference/glossary.md#gateway) handles the request locally.
You need no payment account or API key.

## Write a Response

1. Run `fcx doctor` for calls during startup. For later calls, open
   **Outside calls** in the [report](read-a-report.md). Find the host and
   use the linked [evidence](../reference/glossary.md#evidence) ID to look
   up the method, path and body.
2. Create `fc/fakes/api.payments.test.yml` at the repository root.
   Replace the hostname with the host your service calls. For example,
   this [fake file](../reference/glossary.md#fake-file) accepts a charge
   for 500 cents.

    ```yaml
    - request:
        method: POST
        path: /v1/charges
        body:
          amount: 500
      response:
        status: 201
        body:
          id: charge_test
          paid: true
    ```

3. Commit the file alongside your change. Run `fcx verify` and check that
   **Outside calls** names your file. Review any file marked as changed
   against the API your code expects.

## Match the Request

The method and path must match exactly. Put query parameters under
`request.query`. Only the query parameters and JSON or form fields you
name need to match. Use `response.body_text` for plain text instead of
`response.body`.

List several matching pairs to return different answers in order.
The last answer repeats. Each attempt starts from the first answer.

## Diagnose a Refusal

A refused call returns HTTP 502 with `X-FC-Refused`. Check the host in
`dependency_refused` and compare the logged request with your file.
A failed TLS handshake means the client did not accept the connection.
Check that it uses the supplied CA bundle and proxy variables.

A client that ignores the proxy cannot reach the internet. The gateway
cannot log a call it never sees. Never put real credentials in a fake file.

See [Not Supported Yet](../explanation/what-it-works-with.md#not-supported-yet)
and [Out of Scope](../explanation/what-it-works-with.md#out-of-scope) for workarounds.

## Review a Draft

During `fcx verify`, a missing match gives the runner a chance to ask your
model for a [synthesised answer](../reference/glossary.md#synthesised-answer).
The app receives the reply through the gateway. The real service sees nothing.
Doctor uses committed fakes only.

1. Look for `dependency_synthesised` in the report. Open the draft under
   `fc/fakes/<host>.yml` inside the run folder.
2. Check the method, path, status and response against the provider's API.
   A plausible reply can still be wrong. Remove sensitive data and narrow
   the matching fields to the ones the app relies on.
3. Copy the reviewed pairs into the repository's file for that host.
   Keep any existing pairs. Commit the file and run the check again.

For a streamed Bedrock response, `body_base64` preserves the event stream
bytes. Use only one of `body`, `body_text` and `body_base64`.

To require committed replies, add this to the
[manifest](../reference/glossary.md#manifest).

```yaml
dependencies:
  synthesise: false
```

The runner reuses matching requests during the run. It tries up to 12 new
requests per run, a default to tune. An invalid answer, an exhausted limit
or disabled synthesis leaves a missing match as a refusal.

## Start an SDK Without a Real Key

When unset, `OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, `AWS_ACCESS_KEY_ID`,
`AWS_SECRET_ACCESS_KEY` and `STRIPE_SECRET_KEY` get a
[placeholder](../reference/glossary.md#placeholder). These values let the
SDK start and are [redacted](../reference/glossary.md#redaction) from the evidence. Never supply a real key.
