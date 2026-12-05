# Documentation examples and checks

The code, the tables and the behaviour statements of goceleris.dev/docs are checked here against one celeris commit, the one `go.mod` requires. The writing rules are in [STYLE.md](../STYLE.md).

    bun run check:docs

It needs Go, and on macOS or Windows also Docker, because the io_uring and epoll engines only run on Linux. CI runs it on every pull request. The site build does not need Go.

## Writing a page

1. Put the code in `examples/<page>/`, as programs or functions. Mark the lines a page shows with `// docs:start name` and `// docs:end name`.
2. Test what the code does in `<page>_test.go`. `harness` starts a server on every engine the machine has.
3. Include a file or region with an empty fence:

       ```go file=routing/routing.go region=groups
       ```

4. For a table of options or methods, add its spec to `tables/<page>.json`, put `<!-- table: id -->` and `<!-- end table -->` in the page, and run `go run ./cmd/docsgen` here.
5. Add `claims/<page>.json`: each sentence a reader would rely on, with its tests (`package.TestName`) or the source line that sets it. A page without that file is not checked.

## Driver tables

The tables of what each PostgreSQL type, Redis reply and memcached call does come from celeris's own round-trip matrix, run on Linux. `drivermatrix/` holds what it did, with the commit and the command, and lists where celeris's committed `supported.json` says otherwise. After moving the pin:

    bun scripts/update-driver-matrix.ts
    go run ./cmd/docsgen

## Moving to a newer celeris

    go get github.com/goceleris/celeris@<commit>
    bun run check:docs

Tests in `behaviour/pending_test.go` assert behaviour that is expected to change. When one fails, the change has arrived: delete the test and update the pages.
