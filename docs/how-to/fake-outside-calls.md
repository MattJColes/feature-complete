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

A missing match returns HTTP 502 with `X-FC-Refused`. Check the host in
`dependency_refused` and compare the logged request with your file.
A failed TLS handshake means the client did not accept the connection.
Check that it uses the supplied CA bundle and proxy variables.

A client that ignores the proxy cannot reach the internet. The gateway
cannot log a call it never sees. Never put real credentials in a fake file.

See [Not Supported Yet](../explanation/what-it-works-with.md#not-supported-yet)
and [Out of Scope](../explanation/what-it-works-with.md#out-of-scope) for workarounds.
