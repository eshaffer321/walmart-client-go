# Security Policy

## Supported Versions

Security fixes are released on the current major release line (`v2.x`) of `github.com/eshaffer321/walmart-client-go/v2`. Users should upgrade to the latest `v2.x` release to receive security updates:

| Version | Supported |
| ------- | --------- |
| `v2.x` (`github.com/eshaffer321/walmart-client-go/v2`) | :white_check_mark: |
| `< 2.0` | :x: |

## Reporting a Vulnerability

**GitHub Private Vulnerability Reporting** is enabled for this repository.

If you discover a security vulnerability in `walmart-client-go`, please report it privately using GitHub's advisory workflow:

- **Submit a private report:** <https://github.com/eshaffer321/walmart-client-go/security/advisories/new>
- **GitHub reporting guide:** <https://docs.github.com/en/code-security/security-advisories/guidance-on-reporting-and-writing/privately-reporting-a-security-vulnerability>

**Please do not open public GitHub issues or pull requests for security vulnerabilities.** Public reports can expose users before a fix is available.

To help triage and resolve the issue quickly, please include as many of the following details as possible:

- **Affected version(s):** Release tag (e.g., `v2.3.0`) or commit SHA.
- **Reproduction steps:** Clear instructions or a minimal proof of concept demonstrating the issue.
- **Impact:** What an attacker could achieve and which components or workflows are affected.
- **Suggested fix or workaround:** Optional recommendations if you have them.

## Disclosure & Response Process

We follow a coordinated vulnerability disclosure process:

1. **Acknowledgement:** We aim to acknowledge receipt of private vulnerability reports within **5 business days**.
2. **Assessment & Fix:** We will investigate the report, validate its impact, and collaborate privately with you via the GitHub Security Advisory to prepare and test a fix.
3. **Coordinated Disclosure Timeline:** Please keep details of the vulnerability confidential until a patched release is published or a mutually agreed disclosure date is reached (targeting resolution within 90 days of confirmation).
4. **Advisory Publication:** Once a fix is released, we will publish a GitHub Security Advisory summarizing the vulnerability, affected versions, and remediation steps, with credit to the reporter unless anonymity is requested.

## Credential & Session Data Security

This library and CLI authenticate using captured Walmart browser session credentials and access personal purchase and payment history. When using `walmart-client-go`:

- **Protect local session files:** `~/.walmart-api/cookies.json` (or any custom `CookieFile` / `CookieDir` path) stores live session cookies. On POSIX systems (macOS/Linux), releases `v2.0.2+` create new cookie files with owner-only (`0600`) permissions, and `v2.2.0+` also tightens permissions on existing files when saving; if you previously used an earlier release (`v2.0.0`–`v2.0.1` wrote `0644`, and `v2.0.2`–`v2.1.0` did not tighten pre-existing files), upgrade to the latest `v2.x` release and run `chmod 600 ~/.walmart-api/cookies.json` (or restrict your custom `CookieFile`). On Windows, Go's `0600` mode does not restrict file access and the cookie file inherits its parent directory's ACL, so ensure any custom `CookieDir`/`CookieFile` directory ACL is restricted to your own account.
- **Delete captured cURL files:** Files such as `curl.txt` used with `InitializeFromCurl` or `-init` contain raw session cookies and request headers. Delete them as soon as initialization succeeds.
- **Never commit credentials to version control:** Never check `cookies.json`, `curl.txt`, or `.walmart-api/` into Git or include them in issue reports, logs, or pull requests.
- **Revoke exposed sessions:** If a cookie file or cURL capture is accidentally leaked, sign out of your Walmart account in your browser immediately to invalidate the session before re-initializing.
