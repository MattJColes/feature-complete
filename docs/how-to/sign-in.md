---
description: Give test users a session inside a run without sending real credentials to an identity provider.
---

# Sign In

Use a test account for each role. Never copy real passwords, cookies or
tokens into the [manifest](../reference/glossary.md#manifest).

## Choose a Login

If the app has a local password form or endpoint, use
[`login: ui` or `login: api`](write-a-manifest.md). If it checks a token
against a provider's public keys, simulate that provider. If it owns its
sessions, have a setup command print one per role.

## Simulate a Provider

1. Point your test configuration at the issuer and client ID the app expects.
   A test issuer can include the path of a Cognito user pool.
2. Add this section to `.feature-complete.yml`.

    ```yaml
    auth:
      login: token
      provider:
        issuer: https://auth.example.test/pool
        client_id: web-test
      token_in: {local_storage: session}
      users:
        - role: admin
          email: admin@fc.test
          claims: {team: accounts}
    ```

3. Run `fcx doctor`. Check that the photo for the admin shows the signed-in
   page. Verify a change that needs that role.

The [gateway](../reference/glossary.md#gateway) answers discovery, public
key requests, the token endpoint and Cognito `InitiateAuth`. The issuer host
is covered automatically. For another host, list it under `auth.provider.hosts`.
For Cognito the runner supplies an access token with `client_id` and the
`openid` scope. Other issuers supply an ID token with an audience by default.
The test token lasts one hour and a fresh run has a different signing key.

## Use the App's Own Sessions

Replace the provider with a command that runs after the usual setup.

```yaml
auth:
  login: token
  command: docker compose exec -T app ./print-test-sessions
  token_in: {cookie: session}
  users:
    - role: admin
      email: admin@fc.test
```

Write one JSON object to standard output. For example,
`{"admin":"test-session-value"}`. Use one non-empty token per declared role.
Keep progress messages off standard output. A missing or invalid session
stops the run at login.

## Choose Where the Token Goes

| Setting | Effect |
|---|---|
| `token_in: {cookie: session}` | Sets an HTTP-only cookie at the app's host |
| `token_in: {local_storage: session}` | Sets a key at the app's origin before the first page loads |
| `token_in: {header: Authorization}` | Sends the token with the Bearer scheme. Other header names receive the raw token |

Use exactly one setting. See [sign-in limits](../explanation/what-it-works-with.md)
if your app uses a hosted sign-in page.
