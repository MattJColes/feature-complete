## ADDED Requirements

### Requirement: The browser gets faked hosts' answers from the gateway

The browser's route handler SHALL fulfil a request to a host the gateway
fakes with the gateway's answer, and SHALL abort every other origin that is
not the sandbox app, as before. Nothing MUST leave the run network.

#### Scenario: a page loads a payments script
- **WHEN** a page requests `https://js.stripe.com/v3/` and a fake file covers that host
- **THEN** the browser gets the fake's answer and the call is in the gateway's log

#### Scenario: a page calls an unknown host
- **WHEN** a page requests an origin that is neither the app nor a faked host
- **THEN** the request is aborted
