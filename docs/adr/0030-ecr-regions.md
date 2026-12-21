# 0030. ECR regions of the role's own account

- Status: accepted
- Date: 2026-12-21

## Context

[0029](0029-ecr-login.md) logs the container tools in to the role's own account in the SSO region, plus any extra
registries from the config file. Many organisations keep SSO in one region and their ECR registries in another, so
the login lands in the wrong region and image pulls fail with "authorization token has expired". The extra-registry
list cannot fix this for the role's own account: it is meant for other accounts, and the own-account registry stays
in the SSO region.

## Decision

- `ecr.regions` lists the regions of the role's own account to log in to, one registry per region. Empty (the
  default, including configs without the key) means the SSO region, as in 0029.
- The own-account regions come first, then the extra `ecr.registries`, deduplicated by account and region. The
  recorded own-account access is true when any own-account region got a token, and false only when every
  own-account region answered `ecr.no_access`. `ECRExpiresAt` stays the earliest successful expiry, and the fixed
  `ecr.*` warning codes are unchanged.
- Regions are normalised on load and save (trimmed, lowercased, deduplicated, order kept) and each one must match
  the ECR region pattern. In Settings → ECR they are edited as one comma- or space-separated field.

## Alternatives considered

- **Inferring the registry regions**: there is no AWS call that lists an account's ECR registries for a role, and
  guessing regions would log in to places the user never uses.
- **Reusing `ecr.registries` for the own account**: the own account is added automatically today; making users
  repeat it per role would couple a per-account list to a per-region setting and break the "empty means own
  account" default.

## Consequences

- An organisation with SSO in `sa-east-1` and registries in `us-east-1` sets `ecr.regions: ["us-east-1"]` once and
  every role logs in to the right host.
- The login runs one token request per configured region, so a long list costs a few more calls at load time.
- This supersedes the "SSO region only" part of 0029; the rest of that decision (stdin password, `proxyEndpoint`
  hosts, bounded step, production opt-in) stands.
