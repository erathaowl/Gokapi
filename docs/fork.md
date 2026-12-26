# Gokapi fork documentation

**English** | [Italiano](fork-it.md)

This guide covers all fork-specific features through release [v2.8.1](https://github.com/erathaowl/Gokapi/releases/tag/v2.8.1). The upstream base is [Forceu/Gokapi at 0ff1dd9666cd7cc725ca7bb10162cdccee8cddfc](https://github.com/Forceu/Gokapi/commit/0ff1dd9666cd7cc725ca7bb10162cdccee8cddfc) (application version 2.2.5-dev). For common features such as initial setup, file sharing, storage, users, roles and REST API, consult the [upstream documentation](https://gokapi.readthedocs.io/en/stable/) together with these fork-specific guides.

## Guides

- [Deployment, configuration, migration and backup](fork-deployment.md)
- [Upload defaults, clipboard uploads and file previews](uploads.md)
- [Per-user encryption policies and API](encryption-policy.md)
- [Native TOTP, recovery codes and administrator recovery](totp.md)
- [Native WebAuthn passkeys](passkeys.md)
- [Instance appearance and background images](themes.md)
- [Release automation, tags, development and tests](custom-release-automation.md)

- [Documentation maintenance](README.md)

## Feature comparison

| Capability | Original Gokapi (upstream base) | This fork |
| --- | --- | --- |
| Expiring shares, download limits, file passwords, hotlinks | Yes | Yes |
| Users, roles, permissions, API keys, file requests | Yes | Yes |
| Local/S3 storage, deduplication, SQLite/Redis | Yes | Yes |
| Global encryption levels 0–3, OIDC/header authentication | Yes | Yes |
| Upload defaults (downloads and expiry) | Fixed defaults; explicit upload settings | Configurable environment variables and explicit overrides |
| Public download previews | No dedicated preview feature | Images, text, Markdown, PDF, audio and video |
| Clipboard uploads | Desktop paste for supported content | Desktop paste plus mobile button and native paste fallback |
| Native TOTP and recovery codes | No | Optional per local account, with administrative and offline recovery |
| Native WebAuthn passkeys | No | Passwordless sign-in, autofill, multiple credentials and recovery |
| Per-user encryption policy | Global policy | Inherit, plaintext or strict E2EE on global Level 0/3 |
| Appearance | Custom CSS/JS and favicon | Built-in themes, per-instance editor, custom backgrounds, existing CSS/JS |
| Default root redirect | Upstream repository URL on fresh setup | Local login, with configurable destination and loop protection |
| Docker releases | Upstream Docker Hub builds | Tested AMD64/ARM64 GHCR builds, immutable fork release tags and nightly upstream sync |

Comparison against the [upstream base commit](https://github.com/Forceu/Gokapi/commit/0ff1dd9666cd7cc725ca7bb10162cdccee8cddfc), whose application version is `2.2.5-dev`. It describes the features in [fork v2.8.1](https://github.com/erathaowl/Gokapi/releases/tag/v2.8.1), not a claim about all future upstream versions.

## Compatibility and change history

| Fork version | Changes |
| --- | --- |
| 2.3.0 and earlier | Configurable upload defaults; automated patched builds; bounded public download previews |
| 2.4.0 | Native per-account TOTP, recovery codes, persistent security state, offline recovery; branch-based complete-fork builds |
| 2.4.1 | Root/index redirect loop protection; setup server lifecycle fix |
| 2.4.2 | Fork version and repository link in the footer |
| 2.5.0 | Discoverable WebAuthn passkeys, autofill, credential management, recovery and browser tests |
| 2.6.0 | Mobile clipboard upload and native paste fallback for admin and public upload pages |
| 2.7.0 | Per-user encryption policies, account-scoped E2EE recovery keys, scoped upload chunks/status, policy enforcement, streaming fixes |
| 2.7.1 | Canonical Account Security redirect after passkey operations (including TOTP confirmation) |
| 2.7.2 | Fresh setup defaults to local login; fork-aware cache busting for versioned frontend assets |
| 2.8.0 | Instance themes, background uploads and live preview; synchronized file replacement/expired-file cleanup; release names without fork suffix |
| 2.8.1 | Deleting a user with uploads requires `PERM_DELETE`, even when keeping the files. |

The [GitHub releases](https://github.com/erathaowl/Gokapi/releases) and [upstream comparison](https://github.com/erathaowl/Gokapi/compare/Forceu:master...erathaowl:master) provide source history. The upstream project retains its own versioning and development roadmap.
