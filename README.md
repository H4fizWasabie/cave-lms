# Cave LMS

## Run

Set `DATABASE_URL`, `PUBLIC_BASE_URL`, `EMAIL_FROM`, and `STORAGE_DIR`, then run:

```sh
go run ./cmd/cave-lms
```

`LISTEN_ADDR` is optional and defaults to `:8080`. The app applies embedded Postgres migrations before it starts serving.

`STORAGE_DIR` is a directory on the VPS disk that holds every uploaded Gallery file. It is created if missing, must not be under a public web root, and must be included in the nightly backups together with the database. Uploads are capped at about 2 GB each.

To run it on the VPS, see `docs/deploy.md` for deploys and `docs/runbook.md` for the first install.

`OWNER_EMAIL` is optional. It names the Owner, the one Admin who sees the System log at `/admin/log`; without it nobody does, though errors are still logged.

`CAVETEXT_EXTENSION_IDS` is optional: the comma-separated Chrome extension IDs that may sign in to CaveText through `/cavetext/connect`. Unset, CaveText sign-in is refused. The IDs are in `docs/deploy.md` (CaveText).

`OPENROUTER_API_KEY` and `OPENROUTER_MODEL` are optional. With both, the AI writes Exam questions and Lesson text and marks Written answers through OpenRouter; without them, Written attempts with non-blank answers wait for the Admin to mark them. `OPENROUTER_WEB_SEARCH` (`true` by default) turns its web search on or off. There is no built-in model. `OPENROUTER_DSKP_MODEL` is optional and apart from `OPENROUTER_MODEL`: the model that reads DSKPs for the Teachers Portal; OpenRouter turns each PDF into text with its free parser first, so any text model will do. Unset, DSKP reading is off and the Admin and Teachers are told so. **Set a monthly credit limit on the OpenRouter key**: the app has no spending cap of its own. See `docs/deploy.md` (AI writer).

`BREVO_API_KEY` and `RESEND_API_KEY` are optional. With `BREVO_API_KEY`, verification and reset emails are sent through Brevo from `EMAIL_FROM`; otherwise with `RESEND_API_KEY`, through Resend; with neither, sending fails with an explicit error.

## Create the Admin

Registration can never make an Admin. Run this once per deployment, with the same environment as above:

```sh
read -rsp 'Admin password: ' pw; echo
printf '%s\n' "$pw" | go run ./cmd/cave-lms create-admin --name "Abah" --email abah@example.com
unset pw
```

The password comes from `CAVE_ADMIN_PASSWORD` if set, otherwise from the first line of stdin. It is never a flag. Read it with `read -s` and pipe it in, as above, so it stays out of shell history; make sure `CAVE_ADMIN_PASSWORD` is not set, or it wins over stdin. The account is created verified. If a Learner already uses that email, it is promoted and its password is replaced. The Admin logs in on the normal login page and opens `/admin`.

## Tests

```sh
./test.sh                        # all tests
./test.sh -v ./internal/app      # arguments go to go test
```

`test.sh` starts a throwaway Postgres on a Unix socket in a temp directory, runs `go test` against it and deletes it afterwards. It needs the Postgres server binaries (`initdb`, `pg_ctl`) installed, but no running server, role or `sudo`.

CI (`.github/workflows/ci.yml`) runs `go vet ./...`, `govulncheck ./...` and `./test.sh` on every pull request and push to main; it does not deploy. govulncheck fails on any known vulnerability the code can reach, in a dependency or in the Go version `go.mod` names, so a new one turns CI red until that module or Go is upgraded.

To use your own database instead, set `TEST_DATABASE_URL` to a dedicated test database and run `go test ./...`. Each test copies a migrated template database of its own, made once per test binary, and drops the copy when it finishes, so the user needs permission to create and drop databases. Without `TEST_DATABASE_URL`, the tests that need a database are skipped.
