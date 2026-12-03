# Threat model

Method: STRIDE per trust boundary, followed by abuse cases. The controls referred to here are described in [SECURITY.md](SECURITY.md).

## System and trust boundaries

```mermaid
flowchart LR
  subgraph Internet["Untrusted: Internet / venue Wi-Fi"]
    PT[Participants<br/>anonymous]
    ATT[Attackers / scripts]
  end
  subgraph Org["Semi-trusted: organisation"]
    PR[Presenters]
    AN[Analysts]
    AD[Admins]
  end
  RP[Reverse proxy / TLS]
  subgraph Host["Trusted host (sandboxed)"]
    APP[plenum]
  end
  DB[(Database)]
  IDP[OIDC / SAML IdP]
  PROV[SCIM client<br/>IdP provisioning]
  PT --> RP
  ATT --> RP
  PR --> RP
  AN --> RP
  AD --> RP
  RP -->|B1| APP
  APP -->|B2| DB
  APP -->|B3| IDP
  PROV -->|B4| RP
```

| Boundary | Crossing |
|---|---|
| **B0** | Browser ↔ reverse proxy: TLS |
| **B1** | Reverse proxy ↔ Plenum: trusted proxy CIDRs, forwarded client IP |
| **B2** | Plenum ↔ database: credentials, TLS recommended |
| **B3** | Plenum ↔ IdP: OIDC over HTTPS; SAML metadata fetched over HTTPS; SAML responses arrive through the user's browser (B0/B1) |
| **B4** | Provisioning client → Plenum: SCIM over HTTPS with a static bearer token |

## Assets

| Asset | Why it matters |
|---|---|
| A1 Integrity of live results on the big screen | Reputational: offensive or manipulated content in front of an audience |
| A2 Participant answers and Q&A | Possibly sensitive opinions; anonymity promised |
| A3 Operator accounts and sessions | Control of presentations, data export, user administration |
| A4 Presentation content | Possibly confidential (internal strategy, exams) |
| A5 Availability during a live session | A failed session cannot be repeated |
| A6 Signing secret (`secret.key`) | Token forgery |
| A7 Audit log | Accountability |
| A8 Host | Lateral movement |

## Attackers

| ID | Attacker | Capabilities |
|---|---|---|
| T1 | Prankster in the audience | Has the code; types offensive text; votes many times |
| T2 | Scripted vote stuffer | Automates join and respond; may have several IPs |
| T3 | Remote attacker without the code | Scans and guesses codes, probes the API, floods |
| T4 | Malicious or compromised presenter | Valid presenter account; tries to read other presentations or escalate |
| T5 | Credential attacker | Password spraying, phishing, stolen session cookie |
| T6 | Compromised dependency or RCE | Code execution inside the Plenum process |
| T7 | Malicious IdP user or misconfigured IdP | Arbitrary claims within the IdP tenant |
| T8 | Network attacker on venue Wi-Fi | Passive and active MITM where TLS is absent |

## STRIDE analysis

### Participants → participant API (B0/B1)

| Threat | Example | Mitigation | Residual risk |
|---|---|---|---|
| **S**poofing | Forge another participant's identity | HMAC-signed token bound to presentation and participant | Tokens in browser storage can be copied by someone with device access |
| **T**ampering | Vote for a non-current slide; out-of-range scale values; extra fields | Server-side current-slide check, `NormalizeAnswer`, strict JSON | – |
| **R**epudiation | "I never wrote that" | Participants are anonymous by design; entries can be hidden | Accepted (anonymity is a feature) |
| **I**nformation disclosure | Read quiz answers before the reveal; read speaker notes; see pending Q&A | `PublicSlide` strips `notes` and `correct`; participant frames exclude pending and hidden items | – |
| **D**enial of service | Flood joins and votes; open thousands of streams | Per-IP and per-participant token buckets, `max_streams`, `max_participants`, body limits, bounded queues (`busy` instead of unbounded memory) | A large botnet can still exhaust the network or proxy capacity; use upstream DDoS protection |
| **E**levation | Use the participant token on operator APIs | Separate auth paths; operator APIs need a session cookie plus CSRF | – |

### Operators → operator API

| Threat | Mitigation | Residual risk |
|---|---|---|
| S: credential stuffing and spraying | Argon2id, per-IP login rate limit, account lockout (5 attempts / 15 min), MFA (required per role), SSO | Lockout lets an attacker deliberately lock a known account for 15 minutes |
| S: session theft | `HttpOnly` + `Secure` + `SameSite=Strict` cookie; only a hash is stored server-side; TTL; revocation on password change | XSS would still allow actions *within* the page, which the CSP mitigates |
| T: CSRF | Per-session `X-CSRF-Token` and Origin check | – |
| R: denial of admin actions | Audit log with actor, IP and outcome; retention | A DB-level admin can delete audit rows; forward logs to a SIEM |
| I: IDOR, reading other users' presentations | One central decision (`auth.Allowed` via `loadPres`) on every presentation route, including share grants; `404` instead of `403`; an exhaustive route × role × ownership test | – |
| E: sharing used to escalate (an analyst made editor, a viewer re-sharing, an editor deleting) | Grants are capped by the grantee's global role; only owner, co-owners and admins manage access; delete and share are separate actions that only co-owners get | A co-owner can remove other people's access and delete the presentation, by design |
| I: enumerating colleagues' accounts through the share dialog | Search only for roles that can share, ≥ 3 characters, ≤ 8 results with only name and e-mail, per-user rate limit shared with grants, disabled accounts hidden, `sharing.user_search: exact` to switch suggestions off | Anyone who can share can confirm that a colleague's address has an account; see [SECURITY.md](SECURITY.md#sharing-presentations) |
| S: stolen or guessed password-reset or invitation link | 256-bit verifier stored only as a hash, constant-time compare, 30–60 min (reset) lifetime, single use with an atomic update, newer links and password changes invalidate older ones, token in the URL fragment (not sent in `Referer` or to proxies); a reset revokes all sessions and MFA still applies | Whoever controls the mailbox controls the account (as with any e-mail reset); turn off local login for SSO-only deployments |
| I: learning which addresses have accounts from "Forgot password?" | Identical `202` for every address, with the lookup and e-mail in a background job so timing does not differ; audit records the real outcome | – |
| D: mail bombing a colleague or exhausting the mail relay | Per-IP and per-address limits (3 per 15 min), bounded background jobs and outbox (dropped and logged when full) | Many IPs can still send one reset each to many addresses |
| T: SMTP downgrade or credential sniffing | STARTTLS mandatory in `starttls` mode, certificate verification, implicit TLS available, no AUTH without TLS except on loopback; header fields checked for CR/LF | `security: none` to a remote relay without credentials sends mail in clear text; use it only for a local relay |
| D: expensive endpoints (PPTX conversion, exports) | Require login plus `presentation.create`; size and decompression limits; per-IP API limit | A valid presenter can still create load |
| E: presenter → admin | RBAC matrix; role changes only via `users.manage`; last-admin and self-demotion guards | – |

### OIDC (B3)

| Threat | Mitigation | Residual risk |
|---|---|---|
| Login CSRF and code injection | State in a signed cookie, PKCE S256, nonce check | – |
| Token substitution | go-oidc verifies issuer, audience, expiry and signature | – |
| Privilege via claims | Roles come only from `role_mapping` entries the admin configured; re-evaluated on every login | IdP group administration becomes part of the trust base |
| **Account linking by e-mail** | First SSO login links to an existing local account with the same e-mail, unless that account is bound to another subject; `email_verified=false` is refused; `allowed_domains` | If the IdP lets users choose unverified e-mail addresses *and* omits `email_verified`, a user could take over a not-yet-linked local account with that address. Mitigation: use an IdP that verifies e-mail, set `allowed_domains`, or set `auth.oidc.link_by_email: false` to refuse linking. |
| IdP outage | Lazy discovery; local login can remain enabled as a break-glass path | – |

### SAML (B3)

| Threat | Mitigation | Residual risk |
|---|---|---|
| Forged or modified assertion | Response or Assertion signature required (RSA/ECDSA, SHA-256+); SHA-1, DSA and unknown transforms refused; only certificates from the IdP metadata are trusted | Whoever controls the metadata file or the IdP's TLS endpoint controls login: metadata signatures and `validUntil` are not checked |
| XML signature wrapping (XSW) | Claims are read only from the element goxmldsig returns after verification; exactly one Assertion, as a direct child of the Response; unique IDs; at most one signature per element | – |
| Comment truncation (`a@corp<!---->.evil`) | Text nodes with comments or child elements are refused | – |
| XXE, billion laughs, parser DoS | DOCTYPE, entities, directives and processing instructions refused; 256 KiB, depth and element limits; login rate limit on the ACS | – |
| Replay of a captured response | Single-use stored request ID bound to a signed cookie and RelayState; assertion ID replay cache until expiry; Destination, Recipient, InResponseTo, audience and time checks | – |
| Unsolicited / IdP-initiated injection, login CSRF | IdP-initiated responses are refused; the ACS requires the browser's own state cookie | – |
| Assertion for another SP | Every AudienceRestriction must contain Plenum's entity ID | – |
| Encrypted-assertion oracles | RSA-OAEP only (no PKCS#1 v1.5); AES-CBC only inside a signed Response; the decrypted assertion must be covered by a signature | – |
| Account linking by e-mail | Same as OIDC: `allowed_domains`, `link_by_email`, an account bound to another subject is never relinked | Same as OIDC |
| Weak IdP authentication | `require_authn_context`; `mfa_authn_contexts` decides whether IdP MFA counts | IdP-asserted AuthnContext is trusted as stated |
| Metadata URL outage or tampering | Fetched only at startup and on refresh (size/time/redirect limits, https only); last good copy kept; status in the admin overview | – |

### SCIM provisioning (B4)

| Threat | Mitigation | Residual risk |
|---|---|---|
| Token theft or guessing | ≥ 32-character tokens from files, hashed in memory, constant-time comparison; failed attempts audited and limited per IP; per-token rate limit | A stolen token can create and disable operator accounts until it is rotated (restart with a new token file) |
| Privilege escalation through provisioning | Roles only via the admin-configured `group_role_mapping` and `default_role`; `roles` is read-only; last-admin guard | Whoever administers the mapped IdP groups is part of the trust base |
| Filter injection / DoS | Own filter parser with length, depth and term limits, evaluated in memory (no SQL); 1 MiB bodies; page size ≤ 200 | – |
| Leaver keeps access | Deactivation deletes sessions and e-mail links at once and blocks remote links | Open live presenter connections end only at their next reconnect |
| Cross-site requests | Bearer token only, no cookies | – |

### Database (B2)

| Threat | Mitigation |
|---|---|
| SQL injection | Every query is parameterised; table and column names are constants |
| Credential leak | `dsn_file` and credentials; no DSN in logs or `config print` |
| Data leak through backups | Sessions stored only as hashes, passwords as Argon2id; participant data minimised and pseudonymous; retention purge |
| Unavailability | `/readyz` reports it; the live engine keeps serving from memory while writes queue (`busy` once the queue is full) |

### Reverse proxy (B1)

| Threat | Mitigation | Residual risk |
|---|---|---|
| Spoofed `X-Forwarded-For` to dodge rate limits or forge audit IPs | XFF honoured only from `trusted_proxies`; the right-most untrusted hop is used | A misconfigured (too broad) `trusted_proxies` re-enables spoofing |
| Buffering breaks SSE | `X-Accel-Buffering: no`; documented proxy settings | – |

### Host (T6)

| Threat | Mitigation |
|---|---|
| RCE → spawn a shell, read secrets, pivot | seccomp blocks `execve`, `ptrace` and namespace/mount syscalls; Landlock limits the filesystem to the data directory and a small read-only set; no capabilities; systemd `ProtectSystem=strict`; AppArmor or SELinux confinement |
| Malicious upload → parser exploit | Only header decoding of PNG, JPEG and GIF by the Go standard library; WebP header parsed for dimensions; no SVG; served sandboxed |
| Archive bombs in PPTX | Bounded decompression per entry and in total |

## Abuse cases

| # | Abuse case | Handling |
|---|---|---|
| AB1 | A student types a slur into the word cloud | Mask mode hides offensive words from the cloud entirely (stored as `hidden` for the moderator). Block mode refuses them. The presenter can hide any word with one click, and pre-moderation is available. |
| AB2 | Someone posts a defamatory Q&A question | Q&A pre-moderation; hide or delete; questions are anonymous, but the presenter controls what is shown |
| AB3 | A script votes 10 000 times for one option | One answer per participant. New identities are limited by the per-IP join rate; responses are rate-limited per participant. **Residual risk:** many IPs, or one NAT address at the default 1200 joins/min. Live polls are indicative; do not use them for binding decisions. |
| AB4 | A whole school behind one NAT address joins at once | The join limit is set high (1200/min, burst ~310) for exactly this case. This is the explicit trade-off against AB3. Tune `join_per_minute_per_ip` per deployment. |
| AB5 | Guessing join codes to spy on sessions | Codes are 6 digits (configurable to 12). Every unknown code on any audience route (`/join` and `/live/{code}/…`) costs a token from a per-IP miss budget (`rate_limit.code_misses_per_minute_per_ip`, default 30); once spent, all code lookups from that IP get `429`, so 404-vs-401 answers cannot be used to sweep the code space (≈ 15 000 h per IP for 900 000 codes, vs. minutes before). Participants see only public data. Codes are not secrets: treat presentation content as visible to anyone with the code. |
| AB6 | Unicode tricks (RTL override, zero-width characters) to spoof text or evade the filter | Stripped by `textutil`; the filter folds homoglyphs and leetspeak |
| AB7 | Huge payloads or deeply nested JSON | Body limits, strict decoding, rune limits |
| AB8 | A presenter exports results and leaks identities | Exports are pseudonymous; no participant PII exists |
| AB9 | Replaying a sniffed TOTP code | Replay protection with the last-step counter |
| AB10 | A formula in an open answer (`=HYPERLINK(...)`) | Neutralised in CSV and XLSX exports |
| AB11 | A presenter shares a presentation with a hundred people to spam them with notifications | Notifications are opt-in per grant, can be switched off (`sharing.notify`), share attempts are rate-limited per user, and an access list holds at most 200 people |
| AB12 | A leaver keeps access through a shared presentation | Disabling an account blocks sign-in and invalidates its e-mail links; deleting it removes its grants. With SCIM the IdP disables the account as soon as the person leaves, and their sessions end immediately |
| AB13 | An IdP group owner adds themselves to the admin group | Roles come from `role_mapping`/`group_role_mapping`; SCIM role changes are audited (`scim.user.role`). Keep IdP group ownership as tight as Plenum admin rights |

## Review cadence

Review this model when any of the following is added: IdP-initiated SAML or single logout, SCIM bulk operations, an integration (PowerPoint or Teams add-ins), an AI provider, multi-tenancy, or horizontal scaling.
