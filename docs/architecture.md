# Architecture

PickRole is a Go desktop app with an embedded web UI ([Wails v2](https://wails.io)). The backend talks to AWS and
writes files; the UI (Svelte) shows state and calls backend methods. The reasons behind each choice are in the
[ADRs](adr/README.md), and the technologies in [stack.md](stack.md).

## Components

```mermaid
flowchart LR
  subgraph Window["Window (WebView2 on Windows, WebKitGTK on Linux)"]
    UI["frontend/ (Svelte)<br/>lib/api.ts"]
  end
  subgraph Go["Go process"]
    Main["main.go<br/>Wails: window, dialogs, clipboard"]
    App["internal/app<br/>Service (UI methods)"]
    SSO["internal/sso"]
    CA["internal/codeartifact<br/>internal/ecr"]
    Files["internal/awsfiles<br/>internal/maven"]
    Cfg["internal/config<br/>internal/store"]
    Env["internal/awsenv<br/>endpoint and proxy"]
  end
  AWS[("AWS<br/>SSO OIDC, SSO portal,<br/>CodeArtifact, ECR")]
  Disk[("~/.aws/credentials<br/>~/.aws/sso/cache<br/>~/.m2/settings.xml<br/>PickRole config")]

  UI -- "window.go.app.Service" --> App
  Main -- "implements app.Platform" --> App
  App --> SSO & CA & Files & Cfg
  SSO & CA --> Env --> AWS
  Files & Cfg & SSO --> Disk
```

| Package | Responsibility |
|---|---|
| `main.go` | Thin Wails layer: creates the window, bridges the UI and implements `app.Platform` (open URL, file dialogs, clipboard). |
| `internal/app` | `Service`: every method the UI calls. **Doesn't import Wails**, so it runs and is tested anywhere ([ADR 0008](adr/0008-backend-independent-of-wails.md)). |
| `internal/sso` | Device-code sign-in, renewal with the refresh token, accounts and roles (in parallel), role credentials. |
| `internal/codeartifact` | `GetAuthorizationToken`. `AccessDenied` becomes `ErrNoAccess`: not an error for the user, just "no CodeArtifact". |
| `internal/ecr` | `GetAuthorizationToken` for ECR and the `docker`/`podman`/`helm` login with the password on stdin ([ADR 0029](adr/0029-ecr-login.md)). Fixed `ecr.*` error codes; the password is never stored. |
| `internal/awsfiles` | Edits one section of `~/.aws/credentials`, keeping the rest ([ADR 0005](adr/0005-surgical-file-edits.md)). |
| `internal/maven` | Edits the configured `<server>` entries of `settings.xml` as text, keeping its formatting; `.pickrole.bak` backup. Detects which entries need the CodeArtifact token ([ADR 0022](adr/0022-several-maven-servers.md)). |
| `internal/config` | PickRole's `config.json`, validation, production-account pattern, `sso-session` detection in `~/.aws/config`. |
| `internal/store` | Account cache, recents, favorites, active profile, CodeArtifact access per role. |
| `internal/update` | New-version check on GitHub (API, or the release feed when the API refuses: [ADR 0027](adr/0027-release-feed-fallback.md)), download checked against `SHA256SUMS`, install (Windows `.exe` swap, `pkexec` + dnf/apt on Linux, or a terminal running `pbrun`: [ADR 0028](adr/0028-install-in-a-terminal-and-restart.md)), restart ([ADR 0024](adr/0024-updates-from-the-app.md)), and noticing a version installed while open. |
| `internal/awsenv` | Client endpoint (`AWS_ENDPOINT_URL*`) and proxy: the setting in the config, the environment variables, the Windows or GNOME settings, and the connection test ([ADR 0012](adr/0012-proxy.md), [ADR 0020](adr/0020-proxy-settings-and-gnome.md)). |
| `internal/clipboard` | Copies secrets out of the Windows clipboard history ([ADR 0014](adr/0014-secrets-out-of-clipboard-history.md)). |
| `internal/i18n` | Backend messages in English and Portuguese ([ADR 0018](adr/0018-english-first-localized-ui.md)). |
| `internal/fsutil` | Atomic writes, JSON, `~/` expansion, real path (follows links and junctions). |
| `internal/fakeaws`, `cmd/fakeaws` | Fake AWS for tests ([ADR 0009](adr/0009-fake-aws-for-tests.md)). |

## UI to Go bridge

Wails exposes the public methods of `app.Service` on `window.go.app.Service`. The UI only reaches it through
`frontend/src/lib/api.ts`. Outside Wails (a plain browser, `npm run dev`), `api.ts` uses the mock in
`frontend/src/lib/mock.ts`, with sample data.

The TypeScript types in `frontend/src/lib/types.ts` mirror the Go structs by hand. The `frontend/wailsjs` that Wails
generates is neither used nor committed. When you change an exposed struct, update all three: the Go struct,
`types.ts` and the mock.

In the other direction, the backend sends Wails events when something changes on its own: `overview` after an
automatic renewal and `renew-error` when one fails ([ADR 0023](adr/0023-automatic-renewal.md)). The UI listens through
`onBackendEvent` in `api.ts`.

Errors reach JavaScript as strings. The ones that need a new sign-in start with `LOGIN_REQUIRED`
(`app.LoginRequired`); the UI detects them with `isLoginRequired()`, shows the sign-in and retries the pending action
afterwards.

## Languages

The UI strings live in `frontend/src/lib/i18n/` (`en.ts` is the reference; `pt-BR.ts` must have the same keys, which
TypeScript enforces). The language comes from the `language` preference, where `system` follows the OS and falls back
to English. The UI tells the backend the resolved language with `Service.SetLanguage`, so backend errors, warnings and
dialog titles match; those messages live in `internal/i18n/messages.go`, with a test that every language has every key.

## Flows

### Sign-in (device code)

```mermaid
sequenceDiagram
  participant UI
  participant App as internal/app
  participant OIDC as AWS SSO OIDC
  participant Browser
  UI->>App: StartLogin()
  App->>OIDC: RegisterClient (reuses the cached registration)
  App->>OIDC: StartDeviceAuthorization(startUrl)
  OIDC-->>App: userCode, verificationUriComplete
  App->>Browser: opens the URL (https or loopback only)
  App-->>UI: userCode (to check)
  UI->>App: WaitLogin()
  loop every "interval"
    App->>OIDC: CreateToken(deviceCode)
    OIDC-->>App: AuthorizationPending… until approved
  end
  App->>App: writes ~/.aws/sso/cache/<sha1(session)>.json
  App-->>UI: Overview (fetches accounts if there's no cache)
```

The token is cached in the **AWS CLI format** ([ADR 0006](adr/0006-sso-cache-in-aws-cli-format.md)): a session
opened in PickRole works for `aws --profile` with the same `sso-session`, and the other way around. Renewal uses the
refresh token, without the browser ([ADR 0007](adr/0007-device-code-sign-in.md)).

### Loading a profile

```mermaid
sequenceDiagram
  participant UI
  participant App as internal/app
  participant Portal as AWS SSO portal
  participant CA as AWS CodeArtifact
  UI->>App: LoadProfile(account, role)
  App->>App: checks the account and role against the AWS list
  App->>Portal: GetRoleCredentials
  Portal-->>App: temporary credentials (validated)
  App->>App: writes [default] or [account.role] to ~/.aws/credentials
  opt CodeArtifact enabled
    App->>CA: GetAuthorizationToken (with the role credentials)
    Note over App,CA: ECR, when enabled, does the same and then logs the<br/>configured tools in with the password on stdin (ADR 0029)
    alt has access
      App->>App: writes the token to the configured <server> entries in settings.xml
    else AccessDenied
      App->>App: records "no CodeArtifact" (no warning)
    end
  end
  App-->>UI: LoadResult (files written, warnings)
```

While PickRole is open, the same load runs again in the background shortly before the credentials expire, after
renewing the SSO session if needed ([ADR 0023](adr/0023-automatic-renewal.md)).

## Files PickRole reads and writes

| File | Use | Permissions |
|---|---|---|
| `~/.aws/credentials` (or `AWS_SHARED_CREDENTIALS_FILE`) | Credentials of the loaded profile. Only the profile's section changes. | `0600` |
| `~/.aws/sso/cache/<sha1>.json` | SSO token, AWS CLI format. | `0600` |
| `~/.aws/config` (or `AWS_CONFIG_FILE`) | Read only: detects an `sso-session` on first run. | — |
| Maven `settings.xml` (default `~/.m2/settings.xml`) | CodeArtifact token in the configured `<server>` entries. Must be inside the home folder. | `0600` |
| `settings.xml.pickrole.bak` | Copy of the original, on the first change. | `0600` |
| OS config folder + `pickrole/config.json` | PickRole configuration. | `0600` |
| OS config folder + `pickrole/state.json` | Active profile, recents, favorites and per-role access. Closed schema: an unknown key saves `state.json.rejected` and the app starts empty. The ECR password is never stored here. | `0600` |
| OS cache folder + `pickrole/` | Account cache, recents, favorites. | `0600` |

The config folder is `~/.config` on Linux and `%APPDATA%` on Windows; the cache folder is `~/.cache` and
`%LOCALAPPDATA%`. Every write is atomic: a temporary file in the same folder, then a `rename` over the target. The
app's About dialog shows the real paths on the machine.

## Build and distribution

| Platform | How it's built | Artifact |
|---|---|---|
| Linux, webkit2gtk-4.0 | `scripts/build-linux.sh` in an AlmaLinux 8 container ([ADR 0010](adr/0010-linux-build-on-el8.md)) | RPM for RHEL/Alma/Rocky 8 and 9, `.tar.gz` |
| Linux, webkit2gtk-4.1 | `WAILS_TAGS=webkit2_41 scripts/build-linux.sh` in an Ubuntu 22.04 container ([ADR 0019](adr/0019-second-linux-build-for-webkit2gtk-4-1.md)) | RPM for Fedora, `.deb` for Ubuntu 22.04+ and Debian 12+, `.tar.gz` |
| Windows 10 and 11 | `scripts/build-windows.ps1` ([ADR 0011](adr/0011-portable-windows-exe.md)) | `.zip` with the `.exe` |

The scripts embed the version, commit and date with `-ldflags` (`main.version`, `main.commit`, `main.buildDate`). A
`v*` tag triggers `.github/workflows/release.yml`, which builds everything, computes `SHA256SUMS` and publishes the
release with the notes from `CHANGELOG.md`. The Linux part lives in `.github/workflows/linux-packages.yml`: it packages
both builds (`scripts/package-linux.sh`) and installs each package in a container of its target distribution, failing if
the binary can't find a library.
