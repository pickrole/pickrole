# PickRole

Sign in to **AWS IAM Identity Center** (formerly AWS SSO), pick an account and role, and get working credentials in
**every terminal and IDE**, with no `export` and no script to run per shell. If you use **CodeArtifact**, PickRole also
gets the token and updates Maven's `settings.xml`. And it can log Docker, Podman and Helm in to **ECR** for you.

![PickRole with an active profile](docs/screenshot.png)

Runs on **Linux** (RHEL, Fedora, Ubuntu, Debian and compatible) and **Windows 10 and 11**. The interface is in English and Brazilian
Portuguese. [Leia em português](README.pt-BR.md).

## Why

Credentials from IAM Identity Center usually end up in environment variables, and environment variables live in one
shell. Open a new terminal, an IDE or a background job and you sign in again, and switching accounts means redoing it
everywhere.

PickRole writes the credentials to the files AWS tools already read on their own:

| What | Where |
| --- | --- |
| Temporary credentials | `~/.aws/credentials`, in the `default` profile or in one named profile per account and role (optionally also in `default`) |
| CodeArtifact token | `~/.m2/settings.xml`, only in the `<server>` entries with the configured IDs |
| ECR login | the tool's own config (`docker login` stores it wherever you configured); the password itself is never written by PickRole |
| SSO session | `~/.aws/sso/cache`, in the same format as the AWS CLI |

Switch accounts in PickRole and every terminal uses the new one on its next command.

Scripts that pick a profile by name keep working: **Settings → Preferences** names the profiles with `{account}`,
`{accountId}` and `{role}` (`{accountId}_{role}` gives `111122223333_Developer`), and can also write the same
credentials to `default`.

## Features

- Browser sign-in with a device code, and session renewal without opening the browser again.
- Cached account list: the first start fetches everything from AWS, later starts are instant. One button refreshes it.
- **Pick up where you left off**: your last profile is one Enter away, on the **Home** screen at the top of the account
  list (or `Esc`).
- Search (`Ctrl K`), favorites and recent profiles.
- Production accounts stand out, and loading a role in production asks for confirmation unless its name says it only
  reads (`ReadOnly`, `ViewOnly`, `SecurityAudit`, `Billing`).
- Automatic renewal: while PickRole is open, the active profile's credentials, CodeArtifact token and ECR login are
  renewed before they expire, so terminals don't break every hour. A warning shows when the SSO session itself is
  about to expire.
- Shareable configuration: one person sets it up, exports a `.json`, and the rest of the team imports it.
- Detects an existing `sso-session` in `~/.aws/config`.
- Dark theme by default, with light and follow-the-system options; English and Brazilian Portuguese, following the
  system language by default.

## Install

Download from the [releases page](https://github.com/pickrole/pickrole/releases). Check the files against
`SHA256SUMS` from the same release.

### Linux

Pick the package for your distribution. Each one pulls GTK and WebKitGTK if they're missing and adds PickRole to the
application menu.

| Distribution | Package | Install |
|---|---|---|
| RHEL, AlmaLinux, Rocky Linux 8 and 9 | `pickrole_<version>_el8_x86_64.rpm` | `sudo dnf install ./pickrole_*_el8_x86_64.rpm` |
| Fedora | `pickrole_<version>_fedora_x86_64.rpm` | `sudo dnf install ./pickrole_*_fedora_x86_64.rpm` |
| Ubuntu 22.04+, Debian 12+ | `pickrole_<version>_amd64.deb` | `sudo apt install ./pickrole_*_amd64.deb` |

Other distributions can use a `.tar.gz` with just the binary: `webkit2gtk-4.1` for most current ones, `webkit2gtk-4.0`
for older ones. Every release installs each package on its target distribution and checks that the binary finds all
its libraries.

### Windows

Download `pickrole_<version>_windows_amd64.zip`, extract it and run `pickrole.exe`. It's portable: no installation and
no admin rights, and it uses the WebView2 that ships with Windows. Credentials go to `%USERPROFILE%\.aws\credentials`,
which the AWS CLI and SDKs read.

The `.exe` isn't code-signed yet, so on first run Windows may show "Windows protected your PC": choose **More info →
Run anyway**. If your organization blocks unsigned executables, ask your IT team to allow it.

### From the command line

Find the version and the package for your distribution on the [releases page](https://github.com/pickrole/pickrole/releases)
(the table above says which package is which), then:

1. Download the package, replacing `<version>` and `<file>`:

   ```bash
   curl -LO "https://github.com/pickrole/pickrole/releases/download/<version>/<file>"
   ```

   For example, for `v0.2.0-beta.16` on RHEL:

   ```bash
   curl -LO "https://github.com/pickrole/pickrole/releases/download/v0.2.0-beta.16/pickrole_0.2.0-beta.16_el8_x86_64.rpm"
   ```

2. Download `SHA256SUMS` from the same release:

   ```bash
   curl -LO "https://github.com/pickrole/pickrole/releases/download/v0.2.0-beta.16/SHA256SUMS"
   ```

3. Check that the file wasn't corrupted or tampered with. `SHA256SUMS` lists a fingerprint for every file in the
   release; this recomputes the one for the file you have and compares it. `--ignore-missing` skips the other
   packages you didn't download:

   ```bash
   sha256sum -c SHA256SUMS --ignore-missing
   ```

   It should print `<file>: OK`. If it says `FAILED` or nothing at all, delete the file and download it again — don't
   install it.

4. Install it:

   ```bash
   sudo dnf install ./pickrole_0.2.0-beta.16_el8_x86_64.rpm
   ```

   Use `apt install` instead of `dnf install` for a `.deb`.

### With an AI assistant

An agentic coding assistant with shell access (Claude Code, Copilot CLI, and the like) can run the steps above for
you. Hand it a prompt such as:

> Install the latest PickRole release from https://github.com/pickrole/pickrole/releases for my Linux distribution
> (see the package table in its README). Download the package and `SHA256SUMS` from the same release, verify the
> checksum, then install it with my distribution's package manager. Confirm with me before running the install
> command.

### Updating

PickRole looks for a new version when it starts and every 12 hours after that. When one is out, the **About** button
gets a dot, and About shows the new version with **Update**; to look right away, use **Check for updates** in About.
**Update now** downloads the package for your installation, checks it against the release's `SHA256SUMS` and installs it: on Windows it replaces the `.exe` and
restarts; on Linux the system asks for your password, or PickRole shows the `sudo dnf install …` command to run. On
machines where administrator commands go through `pbrun`, PickRole opens a terminal running `pbrun dnf install …`
and restarts by itself once it's done. When a new version is installed some other way while PickRole is open, About
offers **Restart**. A `.tar.gz` install gets the link to the release page. **Settings → Preferences → Check for new versions** turns the
check off.

### Proxy

By default PickRole finds the proxy by itself: `HTTPS_PROXY`/`HTTP_PROXY` (and `NO_PROXY`) when set, otherwise the
system settings — on Windows the system proxy, PAC scripts included; on Linux the manual proxy from GNOME's network
settings.

If that isn't right for your network, open **Settings → Network**: choose **Manual** and enter the proxy address and
the hosts that skip it, or **No proxy**. **Test connection** checks that AWS answers with the settings on screen,
before you save them, and shows which proxy was used.

Not supported: a PAC script on Linux (use **Manual**), a user and password in the proxy address (set `HTTPS_PROXY`
instead) and proxies that require NTLM or Kerberos authentication (use a local proxy that authenticates for you).

## Getting started

1. Open PickRole. If your team already uses it, choose **Import** and pick the configuration file you got. Otherwise,
   enter the SSO start URL (`https://….awsapps.com/start`) and region.
2. Authorize in the browser. PickRole shows the code so you can check it matches.
3. Pick the account and role. Done: every terminal now uses those credentials.

The **SSO** badge in the header counts down the sign-in token, which AWS issues for about an hour. While PickRole is
open it renews that token by itself before it runs out, without the browser, until the session length your
organization set in IAM Identity Center ends (8 hours by default); then PickRole asks you to sign in again.

### Team configuration file

**Settings → Export** writes a file like this. It holds no secrets, only addresses and names:

```json
{
  "version": 1,
  "sso": { "startUrl": "https://[YOUR-ORG].awsapps.com/start", "region": "us-east-1", "sessionName": "pickrole" },
  "codeArtifact": {
    "enabled": true,
    "domain": "[DOMAIN]",
    "domainOwner": "[ACCOUNT ID]",
    "region": "us-east-1",
    "tools": { "maven": { "enabled": true, "serverIds": ["codeartifact"], "settingsPath": "~/.m2/settings.xml" } }
  },
  "ecr": {
    "enabled": true,
    "registries": [{ "accountId": "123456789012", "region": "us-east-1" }],
    "tools": { "docker": true, "podman": false, "helm": false },
    "inProduction": false
  },
  "preferences": { "profileMode": "default", "theme": "dark", "language": "system" }
}
```

### Maven

**Settings → CodeArtifact → Detect in settings.xml** fills in everything below from your `settings.xml`. To do it by
hand, everything comes from the CodeArtifact repository URL:

```
https://my-domain-111122223333.d.codeartifact.us-east-1.amazonaws.com/maven/releases/
        └─ domain ─┘ └─ owner ──┘                └ region ┘
```

The domain can contain hyphens; the owner account is the 12 digits after the last one.

**Server IDs** are the `<server>` entries that get the token: one per `<repository>`, `<pluginRepository>` or
`<mirror>` pointing to CodeArtifact, with the same `id`. Detection lists those, and every `<server>` whose password is
`${env.CODEARTIFACT_AUTH_TOKEN}`. PickRole only changes `<username>` and `<password>` in these entries, replacing the
variable with the token itself, so no `export` is needed. The first time it changes an existing `settings.xml`, it
keeps a copy in `settings.xml.pickrole.bak`.

For safety, `settings.xml` must be inside your home folder (no network paths, no links pointing outside it), and it's
written readable only by you, since it now holds the token.

Other tools (Gradle, npm, pip, scripts) read `CODEARTIFACT_AUTH_TOKEN` from the environment, which PickRole can't set
in terminals that are already open. For those, **Copy export** next to the loaded profile copies the `export` lines for
the `AWS_*` variables and `CODEARTIFACT_AUTH_TOKEN`, to paste in a terminal; **Copy CodeArtifact token** copies the
token alone.

### ECR

With **Settings → ECR → Log in to ECR** on (off by default), loading a role also logs Docker in to the ECR
registries of that account — Podman and Helm too, if you pick them — so `docker pull` works right away. The login
uses your own credential helpers: PickRole feeds the password on stdin and never writes it anywhere. The account
card then shows “✓ ECR until …” next to the CodeArtifact line. A role without ECR permission, a missing Docker or a
daemon that is down only shows a warning; loading the role always works.

The ECR login is skipped for accounts that look like production unless **Also in production accounts** is on.

**ECR regions** lists the regions of the role's own account to log in to (one registry per region), for when your
registries live in a different region than SSO. Empty means the SSO region. Registries beyond the role's own
account are set only in the config file:

```json
"ecr": {
  "enabled": true,
  "regions": ["us-east-1"],
  "registries": [{ "accountId": "123456789012", "region": "us-east-1" }],
  "tools": { "docker": true, "podman": false, "helm": false },
  "inProduction": false
}
```

See [ADR 0029](docs/adr/0029-ecr-login.md) and [ADR 0030](docs/adr/0030-ecr-regions.md) for how it works.

## Documentation

- [Architecture](docs/architecture.md): components, flows, and the files PickRole reads and writes
- [Stack](docs/stack.md): technologies and why
- [Architecture decision records (ADRs)](docs/adr/README.md)
- [Design](docs/design.md): colors, brand and languages
- [Contributing](CONTRIBUTING.md): setup, testing without an AWS account, conventions, build and release
- [Security](SECURITY.md): how to report vulnerabilities, and the protections in place
- [Changelog](CHANGELOG.md)

## Roadmap

- Tray icon with favorites and the active profile
- Gradle, npm and pip
- More than one SSO organization

## License

[MIT](LICENSE)
