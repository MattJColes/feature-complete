# dependencies Specification

## Purpose

Show how the sandbox answers calls to outside services without reaching them.

## Requirements

### Requirement: Every outside call goes to a gateway inside the run network

fc-runner SHALL start a hardened gateway on the internal network and set
proxy and CA bundle variables for each service. The per-run CA private key
MUST stay in the gateway. A client that bypasses the proxy has no route out.

<!-- anchor: dependencies.gateway -->

#### Scenario: an HTTPS request
- **WHEN** a service uses the configured proxy to call a payment API
- **THEN** the gateway terminates TLS and the call stays inside the network

### Requirement: The gateway answers in a fixed order

The gateway SHALL match the host's fake file from the head by method, path
and specified query and body fields. It SHALL return matching answers in
order within each attempt, repeating the last. When enabled, synthesis SHALL try a missing match before refusal. A refused call MUST get
a 502 with an `X-FC-Refused` header.

<!-- anchor: dependencies.answer -->

#### Scenario: an unmatched payment
- **WHEN** the charge amount differs from every pair in the file and synthesis is off
- **THEN** the call is refused and the run warns `dependency_refused` naming the host

### Requirement: The gateway's control path is closed to the app

The gateway MUST require the runner's random token to load fakes, set the
attempt scope or read the call log, parked calls and answers.

<!-- anchor: dependencies.control -->

#### Scenario: the app reads the log
- **WHEN** a request supplies only a prefix of the token
- **THEN** the gateway refuses it and the log is unchanged

### Requirement: Every outside call is evidence

fc-runner SHALL record the gateway log as redacted network evidence per
attempt and report the calls, fake files used and which files the change touched. It SHALL mark criteria that use a synthesised answer and warn `dependency_synthesised` naming the hosts.

<!-- anchor: dependencies.evidence -->

#### Scenario: the change writes its own fake
- **WHEN** the change adds a fake file that answers a call
- **THEN** the report flags the file and identifies the call's evidence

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

<!-- anchor: dependencies.synthesis -->

### Requirement: Apps get placeholder credentials, never real ones

fc-runner SHALL set placeholder values for well-known SDK credential
variables that the frozen compose model leaves unset, and add them to
redaction. No real credential SHALL enter the sandbox, and the gateway MUST
NOT check a key or a signature.

#### Scenario: an SDK refuses to start without a key
- **WHEN** the app reads `OPENAI_API_KEY` at start and the compose file does not set it
- **THEN** it gets a placeholder, starts, and the placeholder appears in no evidence file

<!-- anchor: dependencies.placeholders -->
