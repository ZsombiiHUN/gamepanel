# Post-quantum encryption

A large enough quantum computer would break the key exchange in today's TLS and SSH (X25519, ECDH, RSA). Nobody has built one yet, but traffic recorded today could be decrypted once someone does. This is called "harvest now, decrypt later". In December 2026 Amazon, Anthropic, Apple, Cloudflare, Google, Microsoft, OpenAI and Oracle jointly urged everyone to move to NIST's post-quantum algorithms now for this reason.

GamePanel's own connections already use **hybrid post-quantum key exchange**: X25519 combined with ML-KEM-768 (NIST FIPS 203). A hybrid stays secure as long as either half holds. ML-KEM protects against a future quantum computer, and X25519 covers any weakness that might still turn up in ML-KEM. You don't need to set anything.

## What is covered

| Connection | Key exchange | Notes |
|---|---|---|
| Node → panel (control websocket, file transfers) | `X25519MLKEM768` | The daemon is built with Go's TLS stack and doesn't override its defaults. Tested in `daemon.TestPanelConnectionIsPostQuantum` |
| SFTP | `mlkem768x25519-sha256` | GamePanel's SFTP server offers this first. OpenSSH 9.9 and newer use it automatically, and OpenSSH 10 prefers it by default. Tested in `daemon.TestSFTPKeyExchangeIsPostQuantum` |
| Panel → outgoing webhooks and email (STARTTLS / TLS) | `X25519MLKEM768` | Used when the receiving server supports it; otherwise the connection falls back to X25519 |
| Browser → panel | Up to your reverse proxy | See [below](#the-browser-connection) |

Stored secrets and tokens use symmetric cryptography and hashes: AES-256-GCM for two-factor secrets, SHA-256 for stored tokens and API keys, HMAC-SHA-256 for webhook signatures, and Argon2id for passwords. A quantum computer at most halves the strength of these (Grover's algorithm), and at these sizes that still leaves a wide margin. Nothing there needs to change.

## The browser connection

The panel speaks plain HTTP behind a [reverse proxy](/panel/reverse-proxy), so the proxy decides which key exchange browsers get. Chrome, Edge, Firefox and Safari all support `X25519MLKEM768`.

- **Caddy 2.10 or newer** (what the installer sets up) uses it by default. Nothing to do.
- **nginx** needs OpenSSL 3.5 or newer (Debian 13, Ubuntu 25.10 and later). Check with `openssl version`, then add this to the `server` block and reload:

  ```nginx
  ssl_ecdh_curve X25519MLKEM768:X25519:prime256v1;
  ```

  With an older OpenSSL, nginx refuses to start with this line. Leave it out until you upgrade.
- **Cloudflare** in front uses it between the browser and Cloudflare by default.

To check, open the panel in Chrome or Edge and open DevTools → **Privacy and security**. The connection should name `X25519MLKEM768`. From a shell with OpenSSL 3.5 or newer:

```sh
openssl s_client -connect panel.example.com:443 -groups X25519MLKEM768 </dev/null 2>&1 | grep -i 'negotiated'
```

## What is not post-quantum yet

Key exchange protects the secrecy of traffic. *Signatures* prove who you are talking to, and those are still classical:

- **TLS certificates** (Let's Encrypt issues ECDSA and RSA). No public CA or browser accepts post-quantum certificates yet.
- **The SFTP host key** (Ed25519). OpenSSH clients don't accept post-quantum host keys yet.
- **Passkeys** (WebAuthn, usually ECDSA P-256), which depend on browsers and authenticators.

Breaking a signature only helps an attacker *during* a connection, by impersonating the server. It can't decrypt traffic recorded earlier, which is why key exchange had to move first. GamePanel will switch to ML-DSA signatures when certificate authorities, browsers and SSH clients support them.

We say "post-quantum key exchange" rather than "quantum-proof" for this reason.
