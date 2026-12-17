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
order within each attempt, repeating the last. An unmatched call MUST get
a 502 with an `X-FC-Refused` header.

<!-- anchor: dependencies.answer -->

#### Scenario: an unmatched payment
- **WHEN** the charge amount differs from every pair in the file
- **THEN** the call is refused and the run warns `dependency_refused` naming the host

### Requirement: The gateway's control path is closed to the app

The gateway MUST require the runner's random token to load fakes, set the
attempt scope or read the call log.

<!-- anchor: dependencies.control -->

#### Scenario: the app reads the log
- **WHEN** a request supplies only a prefix of the token
- **THEN** the gateway refuses it and the log is unchanged

### Requirement: Every outside call is evidence

fc-runner SHALL record the gateway log as redacted network evidence per
attempt and report the calls, fake files used and which files the change touched.

<!-- anchor: dependencies.evidence -->

#### Scenario: the change writes its own fake
- **WHEN** the change adds a fake file that answers a call
- **THEN** the report flags the file and identifies the call's evidence
