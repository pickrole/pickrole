# Changelog

What changed in each version. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and versions
follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.2.0-beta.16] - 2026-12-21

### Added

- **ECR regions**: the regions of the role's own account to log in to (`ecr.regions`, Settings → ECR), for when the
  registries live in a different region than SSO. Empty keeps the SSO region.

## [0.2.0-beta.15] - 2026-12-21

### Added

- **ECR login**: loading or renewing a role can log Docker (and optionally Podman or Helm) in to the ECR registries
  of that role's account, with the password passed only on standard input. The account card shows
  "ECR until 05:10", or a short reason when it fails ("No ECR permission", "Docker unavailable"); a failure never
  stops the role from loading. Off by default, and off in production accounts unless turned on. Settings → ECR.
- Public repository guards: CI and an optional pre-commit hook reject real-looking AWS account IDs, keys and
  internal names (`scripts/check-public.sh`, gitleaks).

### Security

- Built with Go 1.27.5 and `golang.org/x/net` 0.64.0, which fix GO-2026-7049, GO-2026-7051 and GO-2026-7052 in
  the HTTP client.
- `state.json` now has a closed schema: a file with unknown keys is set aside as `state.json.rejected` instead of
  being read.

## [0.2.0-beta.14] - 2026-10-02

### Changed

- **Copy token** is now **Copy CodeArtifact token** and copies the token alone, without `export`; **Copy export**
  still includes the `export CODEARTIFACT_AUTH_TOKEN=…` line.
- **Copy export**, **Copy CodeArtifact token** and the copy button next to the account ID show "Copied" for a moment,
  so there's no need to paste to know it worked.

## [0.2.0-beta.13] - 2026-10-02

### Added

- **Copy export** also includes `export CODEARTIFACT_AUTH_TOKEN=…` when the profile has CodeArtifact access, and
  **Copy token** copies only that line, for Maven, Gradle, npm or pip in a terminal (the token works without the
  `AWS_*` variables). On Windows the copy stays out of the clipboard history, like the credentials.

### Fixed

- The `Ctrl K` and `Esc` hints in the account list no longer break into two lines with wider fonts (Linux), and the
  list is a little wider.

## [0.2.0-beta.12] - 2026-09-29

### Added

- A **Home** entry at the top of the account list goes back to the start screen (continue where you left off, recent
  profiles) after picking an account. `Esc` still does the same.

## [0.2.0-beta.11] - 2026-09-29

A documentation-only release, to try the update flow of 0.2.0-beta.10.

### Changed

- The README says when PickRole looks for new versions (at start and every 12 hours) and how to look right away.

## [0.2.0-beta.10] - 2026-09-29

On machines where administrator commands go through `pbrun`, updating to this version still means copying the command
and reopening PickRole; from here on, PickRole opens the terminal and restarts by itself.

### Changed

- On machines where administrator commands go through `pbrun`, **Update now** opens a terminal running the
  `pbrun dnf install …` command, so there is nothing to copy, and PickRole restarts into the new version once it's
  installed. The command is still shown in case no terminal appears.

### Added

- When a new version is installed some other way while PickRole is open, the **About** button gets a dot and About
  offers **Restart** (checked every few hours; updates are meant to go through PickRole).

## [0.2.0-beta.9] - 2026-09-28

A documentation-only release, to try updating from inside PickRole.

### Changed

- The README explains the **SSO** badge: AWS issues the sign-in token for about an hour, PickRole renews it by itself
  while open, and the organization's session length decides when to sign in again.

## [0.2.0-beta.8] - 2026-09-28

Where **Check for updates** fails with HTTP 403, install this version by hand (see the README); from here on, PickRole
finds new versions through the release page when the GitHub API refuses.

### Fixed

- **Check for updates** no longer fails with HTTP 403 on company networks: when the GitHub API refuses (its limit per
  network address, or a proxy that only allows `github.com`), PickRole reads the release page's feed instead. When the
  check still fails, the message says why (GitHub's limit, the proxy, no answer in time) instead of showing a URL,
  and it no longer squeezes the button in **About**.

## [0.2.0-beta.7] - 2026-09-28

On machines where administrator commands go through `pbrun`, install this version by hand, replacing `sudo` with
`pbrun` in the command PickRole shows; later versions show the `pbrun` command themselves.

### Changed

- On Linux machines where administrator commands go through `pbrun`, updates skip the password prompt, which can't
  work there: PickRole downloads and checks the package and shows the `pbrun dnf install …` command to run.
- The new-version notice moved from a header badge to the **About** button, which gets a dot; About shows the new
  version with **Update**, and **Check for updates** checks right away. Updates that fix a security issue (a
  `Security` section in their release notes) show in orange and say so.

## [0.2.0-beta.6] - 2026-09-28

### Added

- Profile names follow a format in **Settings → Preferences**, with `{account}`, `{accountId}` and `{role}`, so the
  profiles scripts already use (such as `111122223333_Developer`) get the fresh credentials. The default stays
  `{account}.{role}`. **Also write to the default profile** writes the same credentials to `[default]`, for tools and
  scripts that don't set `AWS_PROFILE`.

## [0.2.0-beta.5] - 2026-09-28

Install this version by hand (see the README); from here on, PickRole offers each new version itself.

### Added

- New-version notice and updates from the app: a badge in the header when a newer release is out. **Update now**
  downloads the right package, checks it against `SHA256SUMS`, installs it and restarts (Windows), or installs it
  through the system password prompt (Linux), with a ready-to-paste command when that isn't possible.
  **Settings → Preferences → Check for new versions** turns it off.
- Automatic renewal: while PickRole is open, the active profile is loaded again a few minutes before its credentials
  expire, with a new CodeArtifact token, and the SSO session is renewed with its refresh token when needed. Terminals
  no longer break when the role credentials expire. It doesn't change the recent list, and **Settings → Preferences**
  can turn it off.

### Changed

- The theme is dark by default (it followed the system before). Light and "Same as system" are still in
  **Settings → Preferences → Theme**, and configs that already chose one keep it.
- The CodeArtifact **Repository** field is gone: nothing used it, since the token depends only on the domain, owner
  account and region. The "Pick up where you left off" and "Recent" headings match the account list.
- The account list headings (Favorites, All accounts) stand out more: stronger color, the number of accounts, a
  divider, and a star for favorites.
- Building from source needs Go 1.26 or later, required by the updated `golang.org/x/net`.

## [0.2.0-beta.4] - 2026-09-27

### Added

- The CodeArtifact token goes to several Maven `<server>` entries at once, one per repository, plugin repository or
  mirror. **Settings → CodeArtifact → Detect in settings.xml** finds them: repositories whose URL is CodeArtifact and
  servers whose password reads `${env.CODEARTIFACT_AUTH_TOKEN}`. It also fills the domain, owner account and region
  from the repository URL. Configs with a single `serverId` keep working.
- README: step-by-step command-line install (download, verify the checksum, install) and a ready-made prompt for
  installing with an AI coding assistant.
- **Settings → SSO connection**: buttons to copy the start URL and the region, for other apps that sign in to the same
  organization, such as Kiro or the AWS Toolkit.

## [0.2.0-beta.3] - 2026-09-27

### Fixed

- In production, roles whose names only contained "read", "view", "audit" or "billing" (such as `DataReadWrite` or
  `OverviewAdmin`) loaded without confirmation. Only names that say the role only reads, as whole words (`ReadOnly`,
  `ViewOnly`, `SecurityAudit`, `Billing`), skip it now, and any word such as `Write` or `Admin` asks for confirmation.
- The comment PickRole writes in `~/.aws/credentials` and the version suffix of modified local builds are in English.

### Security

- "Copy export" validates the credentials itself and quotes every value before they reach the clipboard.
- The build scripts refuse a version with characters outside letters, digits, `.`, `-` and `_`.
- Dependabot also watches the frontend packages.

## [0.2.0-beta.2] - 2026-09-26

First public release, and a beta: everything planned for 0.2.0 is in, and it needs testing on real networks and AWS
organizations before the final release. Report problems in the [issues](https://github.com/pickrole/pickrole/issues).

### Security

- The binaries are built with Go 1.27.1, and a build fails when a binary contains a known vulnerability
  (`govulncheck`). `0.1.0` and `0.2.0-beta.1`, published before this repository became public, were built with Go 1.25,
  whose standard library has known vulnerabilities fixed since.

### Added

- Linux packages for current distributions: an RPM for Fedora and a `.deb` for Ubuntu 22.04+ and Debian 12+, built
  against webkit2gtk-4.1. The RHEL, AlmaLinux and Rocky Linux 8 and 9 RPM is now named `pickrole_<version>_el8_x86_64.rpm`.
  Every release installs each package on its target distribution and checks that the binary finds all its libraries.
- The interface is now in English and Brazilian Portuguese. It follows the system language by default, with English
  as the fallback, and can be changed in **Settings → Preferences → Language**.
- **Settings → Network**: choose the proxy (automatic, manual with exceptions, or none) and test the connection to AWS
  before saving.
- On Linux, the automatic proxy now includes the manual proxy from GNOME's network settings, so PickRole works behind a
  proxy when started from the application menu.
- Documentation: architecture, stack, design, architecture decision records, contributing guide and security policy.

### Changed

- The header shows the active profile (account / role, PROD tag in production) and opens its account on click; it
  says when the role credentials have expired. The footer keeps only errors and the cache time.
- The sign-in screen has a back button: to the accounts or, on first use, to the settings.
- Documentation is now in English, with a Portuguese summary in `README.pt-BR.md`.
- The README screenshot shows the current look.

### Fixed

- Sign-in no longer fails with `InvalidClientException` when AWS stops accepting the saved OIDC client registration:
  PickRole registers again and retries.
- Windows: the `.exe` file properties (Details tab) show the version, description and product name, and the version
  follows the release instead of staying at 0.1.0.
- Release notes now come from this changelog instead of pull request titles.

## [0.1.0] - 2026-09-26

First release, published before this repository became public.

### Features

- Browser sign-in to AWS IAM Identity Center with a device code, and session renewal without the browser.
- Cached account and role list, search (`Ctrl K`), favorites and recent profiles.
- Credentials written to `~/.aws/credentials`, in the `[default]` profile or in one profile per account and role.
- CodeArtifact token written to Maven's `settings.xml`.
- Production accounts highlighted, with confirmation for write roles.
- Configuration that can be exported and imported by a team; detection of an `sso-session` in `~/.aws/config`.
- Proxy from environment variables and, on Windows, from the system proxy (PAC included).
- Opening screen, About dialog with version and build details, and light and dark themes.

### Platforms

- RHEL 8 and 9 (RPM and `.tar.gz`) and Windows 10 and 11 (portable `.exe`).

### Known limitations

- The interface hasn't been checked on Linux (WebKitGTK) or against a real AWS yet; the flow was tested against the
  project's fake AWS.
- On Linux, the GNOME proxy settings aren't read: use `HTTPS_PROXY`.
- The binaries aren't signed.

[Unreleased]: https://github.com/pickrole/pickrole/compare/v0.2.0-beta.16...HEAD
[0.2.0-beta.16]: https://github.com/pickrole/pickrole/compare/v0.2.0-beta.15...v0.2.0-beta.16
[0.2.0-beta.15]: https://github.com/pickrole/pickrole/compare/v0.2.0-beta.14...v0.2.0-beta.15
[0.2.0-beta.14]: https://github.com/pickrole/pickrole/compare/v0.2.0-beta.13...v0.2.0-beta.14
[0.2.0-beta.13]: https://github.com/pickrole/pickrole/compare/v0.2.0-beta.12...v0.2.0-beta.13
[0.2.0-beta.12]: https://github.com/pickrole/pickrole/compare/v0.2.0-beta.11...v0.2.0-beta.12
[0.2.0-beta.11]: https://github.com/pickrole/pickrole/compare/v0.2.0-beta.10...v0.2.0-beta.11
[0.2.0-beta.10]: https://github.com/pickrole/pickrole/compare/v0.2.0-beta.9...v0.2.0-beta.10
[0.2.0-beta.9]: https://github.com/pickrole/pickrole/compare/v0.2.0-beta.8...v0.2.0-beta.9
[0.2.0-beta.8]: https://github.com/pickrole/pickrole/compare/v0.2.0-beta.7...v0.2.0-beta.8
[0.2.0-beta.7]: https://github.com/pickrole/pickrole/compare/v0.2.0-beta.6...v0.2.0-beta.7
[0.2.0-beta.6]: https://github.com/pickrole/pickrole/compare/v0.2.0-beta.5...v0.2.0-beta.6
[0.2.0-beta.5]: https://github.com/pickrole/pickrole/compare/v0.2.0-beta.4...v0.2.0-beta.5
[0.2.0-beta.4]: https://github.com/pickrole/pickrole/compare/v0.2.0-beta.3...v0.2.0-beta.4
[0.2.0-beta.3]: https://github.com/pickrole/pickrole/compare/v0.2.0-beta.2...v0.2.0-beta.3
[0.2.0-beta.2]: https://github.com/pickrole/pickrole/releases/tag/v0.2.0-beta.2
