## What changes for the user


## How it was tested

- [ ] `go vet ./...`
- [ ] `go test -race ./...`

## Checklist

- [ ] No code path returns a secret value to the agent
- [ ] Tool names and response fields stay compatible (added, not renamed)
- [ ] No new network connections, no telemetry
- [ ] `CHANGELOG.md` updated
