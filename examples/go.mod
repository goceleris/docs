// The examples and behaviour tests behind goceleris.dev/docs.
//
// The celeris version required here is the one every page is checked against.
// Move it with: go get github.com/goceleris/celeris@<commit>, then run
// `bun run check:docs` and fix what fails.
module github.com/goceleris/docs/examples

go 1.27.4

require (
	github.com/goceleris/celeris v1.5.12-0.20261205171953-2fde70186117
	github.com/goceleris/celeris/middleware/compress v0.0.0-00010101000000-000000000000
	github.com/goceleris/celeris/middleware/metrics v0.0.0-00010101000000-000000000000
	github.com/goceleris/celeris/middleware/otel v0.0.0-00010101000000-000000000000
	github.com/goceleris/celeris/middleware/protobuf v0.0.0-00010101000000-000000000000
	go.opentelemetry.io/otel v1.48.0
	go.opentelemetry.io/otel/sdk v1.48.0
	go.opentelemetry.io/otel/trace v1.48.0
	golang.org/x/net v0.65.0
	google.golang.org/protobuf v1.36.12
)

require (
	github.com/andybalholm/brotli v1.3.0 // indirect
	github.com/beorn7/perks v1.0.1 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/klauspost/compress v1.21.0 // indirect
	github.com/munnerz/goautoneg v0.0.0-20191010083416-a7dc8b61c822 // indirect
	github.com/pandatix/go-abnf v0.5.5 // indirect
	github.com/prometheus/client_golang v1.25.0 // indirect
	github.com/prometheus/client_model v0.6.3 // indirect
	github.com/prometheus/common v0.74.0 // indirect
	github.com/prometheus/procfs v0.22.0 // indirect
	go.opentelemetry.io/auto/sdk v1.2.2 // indirect
	go.opentelemetry.io/otel/log v1.48.0 // indirect
	go.opentelemetry.io/otel/metric v1.48.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.45.0 // indirect
)

// Provisional: celeris main plus the pull requests reviewed clear and not yet merged,
// exported by hand to .celeris-provisional (see its PROVISIONAL file). Remove this
// line, and go get the merge commit, when they have merged.
replace github.com/goceleris/celeris => ../.celeris-provisional

// The middleware that are modules of their own, from the same export.
replace github.com/goceleris/celeris/middleware/metrics => ../.celeris-provisional/middleware/metrics

replace github.com/goceleris/celeris/middleware/otel => ../.celeris-provisional/middleware/otel

replace github.com/goceleris/celeris/middleware/compress => ../.celeris-provisional/middleware/compress

replace github.com/goceleris/celeris/middleware/protobuf => ../.celeris-provisional/middleware/protobuf
