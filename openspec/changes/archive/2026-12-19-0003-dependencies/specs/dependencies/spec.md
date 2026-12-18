## ADDED Requirements

### Requirement: Every outside call goes to a gateway inside the run network

fc-runner SHALL start one `fc-gateway` helper container on the run network,
hardened like every sandbox container and with no route out. It SHALL give
every service in the frozen compose model proxy variables that point at the
gateway, and a CA made for this run through the usual CA bundle variables.
The CA's private key MUST NOT leave the gateway.

#### Scenario: the app calls a payment API
- **WHEN** the app sends a request to `https://api.stripe.com/v1/charges`
- **THEN** the request reaches the gateway and nothing leaves the run network

#### Scenario: a client ignores the proxy
- **WHEN** a client in the app connects to an outside host directly
- **THEN** the connection fails as before, and `fcx doctor` names the host it saw fail

### Requirement: The gateway answers in a fixed order

The gateway SHALL answer each call from the first of: a fake file in the
head's `fc/fakes/<host>.yml` whose request matches; a synthesised answer,
when `dependencies.synthesise` is true and the cap allows; otherwise a 502
refusal with an `X-FC-Refused` header, sent at once.

#### Scenario: a committed fake
- **WHEN** a fake file has a pair whose method, path and named body fields match the call
- **THEN** the gateway returns that pair's response and synthesises nothing

#### Scenario: synthesis turned off
- **WHEN** `dependencies.synthesise` is false and no fake matches
- **THEN** the call is refused and the run warns `dependency_refused` naming the host

### Requirement: Synthesis runs outside the sandbox and is grounded in the app

fc-runner SHALL make every synthesis model call itself, as a durable step,
for a call the gateway parks. The prompt SHALL carry the redacted request in
`DEPS` markers, earlier calls to the host in the attempt, the files that
name the host or path, the criterion and the app's seed files. The answer
MUST validate against its schema, or the call is refused. Each answer SHALL
be saved as a draft fake file in the run folder.

#### Scenario: a create then a read
- **WHEN** the app creates an object and then reads it back in one attempt
- **THEN** the synthesised read returns the fields the create sent

#### Scenario: the app calls a model API
- **WHEN** the app streams a chat completion from OpenAI
- **THEN** the model answers the app's prompt and an encoder returns it in OpenAI's stream format

### Requirement: The gateway's control path is closed to the app

The gateway SHALL serve parked calls, answers and its call log only on a
path holding a random token that only fc-runner knows. Any other request to
the gateway that is not an outside call MUST be refused.

#### Scenario: the app reads the log
- **WHEN** the app requests the gateway's log path without the token
- **THEN** the gateway refuses it and the log is unchanged

### Requirement: Apps get placeholder credentials, never real ones

fc-runner SHALL set placeholder values for well-known SDK credential
variables that the frozen compose model leaves unset, and add them to
redaction. No real credential SHALL enter the sandbox, and the gateway MUST
NOT check a key or a signature.

#### Scenario: an SDK refuses to start without a key
- **WHEN** the app reads `OPENAI_API_KEY` at start and the compose file does not set it
- **THEN** it gets a placeholder, starts, and the placeholder appears in no evidence file

### Requirement: Every outside call is evidence

The gateway's log of each criterion attempt SHALL be a `network` evidence
item from the tool, with bodies redacted on write. The result SHALL list the
outside calls and the fake files used, flag fake files the change touched,
mark each criterion that used a synthesised answer, and warn
`dependency_synthesised` naming the hosts.

#### Scenario: the change writes its own fake
- **WHEN** the change adds `fc/fakes/api.stripe.com.yml` and a criterion uses it
- **THEN** the report lists the file as touched by the change
