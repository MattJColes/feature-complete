# fcx init fixtures

Repo layouts that `fcx init` drafts a manifest for. Each matches an example in
`examples/manifests/` on build, start and tests. They hold only the files
detection reads; none of them builds or runs.

The `*-nodocker` fixtures have no Dockerfile, so `fcx init` drafts one. The
Go one is built by a Docker test.
