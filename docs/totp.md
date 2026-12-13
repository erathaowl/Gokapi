# Native TOTP authentication

**English** | [Italiano](totp-it.md)

TOTP is optional for each account and available only for Gokapi's internal username/password authentication when the configured public Server URL uses HTTPS. OAuth2/OIDC and trusted-header authentication remain the responsibility of the external identity provider. Public file links and permanent API keys are unchanged.

## Enable and use

1. Sign in and open Security.
2. Enter the current password and select Enable TOTP.
3. Scan the QR code or enter the displayed secret into an authenticator app. The settings are SHA1, six digits and a 30-second period.
4. Confirm a valid code. Enrollment expires after five minutes and does not enable MFA until confirmed.
5. Copy or download the ten recovery codes. Store them offline or in a trusted password manager.

Every subsequent password login requires an authenticator code or an unused recovery code. A user-verified registered passkey provides an alternative login path; see [native passkeys](passkeys.md). A code is accepted at most once per time step, with one interval of clock skew. The server limits attempts per account and IP, and pending challenges expire after five minutes or five attempts. Keep the system clock synchronized using NTP.

Use Security to regenerate recovery codes or disable MFA. Both actions require your password and a valid factor. Regeneration invalidates all previous recovery codes. Changes revoke prior sessions and temporary API keys; you receive a new session after successful self-service changes. Persistent API keys remain independent credentials.

## Administrative and local recovery

An admin with Manage Users permission may reset a regular user's TOTP after fresh authentication; only the Super Admin may reset another administrator. Nobody can reset the Super Admin from the web UI. Password resets do not disable TOTP.

If both the authenticator and recovery codes are lost, stop the running server and run the local recovery command with access to the same persistent configuration and database:

```bash
gokapi --reset-totp admin
```


For a Docker Compose service named gokapi, stop the serving instance and run the same image and mounts:

```bash
docker compose stop gokapi
docker compose run --rm gokapi --reset-totp admin
docker compose up -d gokapi
```


If your service overrides the entrypoint or command, invoke /app/gokapi directly in the recovery container. Run the command with the same container user and configuration directory. This operator-only command removes the factor, invalidates sessions and temporary API tokens, and logs the reset. It does not change the password.

## Backup and migration

The secret is AES-256-GCM encrypted with a persistent random 32-byte key stored as totp.key in the Gokapi configuration directory, with mode 0600. The database holds private MFA records and hashed recovery codes, independently of upstream schema version numbers. Both SQLite and Redis support atomic consumption. The database migration command preserves the MFA records; copy the key alongside the database when moving an installation.

Back up the key and database together; do not expose the configuration directory to the web. Startup fails if enrolled credentials cannot be decrypted. If the key is irretrievably lost, offline reset is required for every affected account. This is intentionally fail-closed.

## Deployment and rollback

Use HTTPS at the public reverse proxy and configure Gokapi's Server URL to match it. Do not expose the unencrypted backend port publicly. Pending MFA and CSRF cookies are Secure and HttpOnly; the authentication session cookie is Secure with an HTTPS Server URL.

The pending challenges and rate limiters use process-local state, consistent with Gokapi's existing authentication architecture. Operate a single serving process; a server restart invalidates pending challenges. SQLite/Redis MFA verification is atomic even when competing requests arrive.

Do not roll back to an old Gokapi binary or image without TOTP while accounts are enrolled. Such binaries ignore the independent MFA records and can permit password-only access. Use tested fork release tags at or after 2.4.0 and preserve the persistent key.

## Configuration reference

TOTP is enrolled per account; there is no separate environment variable to globally enable enrollment or set its algorithm. Internal authentication and an HTTPS public ServerUrl are required. Algorithm, digit count, interval, skew, recovery-code count and pending-challenge lifetime are fixed by the implementation as described above. Keep the persistent config directory writable when creating totp.key, and ensure the serving process can read it thereafter. Account-security changes use the existing protected session and CSRF mechanism. See [deployment and backups](fork-deployment.md).
