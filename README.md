# go-gin-prometheus

## New Features

1. add `go.mod`
2. Fix [GO-2022-0322](https://pkg.go.dev/vuln/GO-2022-0322)
3. close HTTP body
4. some vet error

## Bounded request metric labels (opt-in)

For production exporters, avoid unbounded user-controlled URL, method, and Host
labels. Configure the middleware before installing it on your router:

```go
p := ginprometheus.NewPrometheus("gin")
p.UseBoundedRequestLabels("api.example.com", "mcp.example.com")
p.Use(router)
```

The existing counter and duration histogram names and label keys are retained.
`url` becomes the registered Gin route template, with `unmatched` for routes
without a template; non-standard methods use `OTHER`; hosts are restricted to
the explicit allowlist (case-insensitive, ignoring ports) or `other`. With an
empty allowlist every request uses the `other` host bucket. This option ignores
legacy custom URL mappers and context-derived URL labels to prevent raw paths
re-entering bounded mode. The historical defaults are unchanged for callers
that do not opt in. Consumers migrating dashboards should account for the new
bounded label values, rather than rewriting previously stored data.
