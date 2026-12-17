# fcx init Fixtures

These repo layouts match examples in `examples/manifests/` on build, start
and tests. Most contain only the files detection reads.

The `*-nodocker` fixtures exercise Dockerfile drafting for Go, Node, Python
and Rails. Building an image checks the draft. It does not check application
startup. For example, the Rails fixture has a stub for `bin/rails`.
