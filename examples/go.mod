// The examples and behaviour tests behind goceleris.dev/docs.
//
// The celeris version required here is the one every page is checked against.
// Move it with: go get github.com/goceleris/celeris@<commit>, then run
// `bun run check:docs` and fix what fails.
module github.com/goceleris/docs/examples

go 1.27.4

require (
	github.com/goceleris/celeris v1.5.12-0.20261205171953-2fde70186117
	golang.org/x/net v0.62.0
)

require (
	golang.org/x/sys v0.49.0 // indirect
	golang.org/x/text v0.43.0 // indirect
)

// Provisional: celeris main plus the pull requests reviewed clear and not yet merged,
// exported by hand to .celeris-provisional (see its PROVISIONAL file). Remove this
// line, and go get the merge commit, when they have merged.
replace github.com/goceleris/celeris => ../.celeris-provisional
