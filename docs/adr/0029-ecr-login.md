# 0029. Automatic ECR login when a role is loaded

- Status: accepted, superseded in part by [0030](0030-ecr-regions.md)
- Date: 2026-09-29

## Context

After loading a role, the user still has to run `docker login` (or the Podman/Helm equivalent) by hand before
pulling images, with a token that lasts 12 hours and has nothing to do with the role credentials. PickRole already
gets a CodeArtifact token at load time and renews the profile before it expires ([0023](0023-automatic-renewal.md)),
so the ECR login belongs in the same place. The ECR password is a secret like any other: it must never reach disk,
logs or errors.

## Decision

- When a role is loaded, PickRole gets an ECR authorization token with the SDK (`internal/ecr`), exactly like the
  CodeArtifact token, and logs each configured tool in: `docker login --username AWS --password-stdin <registry>`
  (Podman the same; Helm with `registry login`). The password goes only on stdin, so the user's own
  `credsStore`/`credHelpers` apply and PickRole never edits `~/.docker/config.json`.
- The registry host comes only from the response's `proxyEndpoint`: it must be `https` and an ECR host of the
  requested account. PickRole never builds the host itself.
- The own account (in the SSO region) is always included; extra registries are file-only config. The whole ECR
  step is bounded (90 s, 60 s per tool) and failures are fixed `ecr.*` codes: they warn, but never block loading
  the role.
- Renewal happens at `min(credentials, ECR expiry) − 10 min`, so a token that would outlive the role session is
  still refreshed in time (and one that expires first is refreshed too).
- Off by default, and off for production-looking accounts unless `ecr.inProduction` is set.
- `state.json` has a closed schema: an unknown key copies the file to `state.json.rejected` (0600) and the app
  starts with an empty state, instead of silently dropping data from another version.

## Alternatives considered

- **The AWS CLI (`aws ecr get-login-password`)**: adds a dependency on a tool the user may not have, and a shell
  or a second process to feed. The SDK is already there for CodeArtifact.
- **Writing the registry auth into `~/.docker/config.json`**: fights the user's credential helpers and other
  tools' settings, and leaves a long-lived copy of the token on disk. The login command lets Docker store it
  wherever the user configured.
- **A logout when the profile changes**: out of scope. Logins from a previous load expire with their token and
  are overwritten by the next one.

## Consequences

- `docker pull` works right after loading a role, with no extra step, when ECR is on.
- The ECR password exists only in memory between `GetAuthorizationToken` and the tool's stdin; the canary test in
  `internal/app` asserts it appears in no file, output, argv or JSON.
- A tool that is missing or whose daemon is down is a warning (`ecr.docker_unavailable` and friends), never a
  failed load.
- Production accounts get no ECR login unless the user opts in with `inProduction`, like the load confirmation.
