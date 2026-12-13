# Reproducible checks

The application tests live next to the Go source. This directory keeps
disposable interoperability scenarios and the scripts that seed and drive them.

From the repository root:

```sh
go test ./...
go test -tags s3 ./...
go -C shell test ./...
bash qa/local-sync-e2e.sh
bash qa/joplin-server-e2e.sh
bash qa/s3-e2e.sh
```

Read the corresponding guides in `docs/` before running a scenario. Scenario
profiles and targets belong under `qa/run/`; they are not application profiles.

The WebDAV and Nextcloud targets have no script here: the automated tests use a
fake WebDAV server, and [docs/webdav-test.md](../docs/webdav-test.md) is the
manual rehearsal for a real server (two vaults, one disposable folder).

`qa/features.csv` is the machine-readable feature specification, and
`qa/collect_go.py` maps the Go suites onto it. That script builds both Go
modules before it runs any test, so a desktop shell that does not compile
fails the run instead of passing quietly; the shell needs
`bash shell/prepare-mygo.sh` first, as CI does. The seed scripts and
`qa/test_*.py` run against disposable backends. Results, screenshots and
activity logs are generated outputs and are deliberately not versioned.

The UI is verified by the Go tests in `shell/`, not by a browser: the browser
preview and its Playwright scripts are gone. The product film is rendered from
native captures, as `qa/promo/README.md` describes.
