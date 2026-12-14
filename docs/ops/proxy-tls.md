# Proxy and TLS

The app never terminates TLS. It listens on plain HTTP inside its container and trusts forwarded headers
(`X-Forwarded-For`, `X-Forwarded-Proto`) only from the addresses in `<APP>_TRUSTED_PROXIES`. TLS is Caddy's job,
or your own reverse proxy's. The setup script asks for the mode and writes it to `.env` as `CADDY_TLS_MODE`, a
setting read only by Caddy and the setup script, never by the app.

| `CADDY_TLS_MODE` | What runs | App settings the setup writes |
|---|---|---|
| `localhost` | no Caddy; the app on `127.0.0.1:<port>` over plain HTTP | loopback `<APP>_PUBLIC_URL`, no trusted proxies |
| `acme` | Caddy with automatic certificates (Let's Encrypt or ZeroSSL) for the host of `<APP>_PUBLIC_URL` | trusted proxies = the compose network |
| `own-cert` | Caddy with your certificate and key files | trusted proxies = the compose network |
| `own-proxy` | no Caddy; the app port is published for your proxy | trusted proxies = your proxy's addresses |

## acme

The host name of `<APP>_PUBLIC_URL` must resolve to this machine, and ports 80 and 443 must be reachable from the
internet for the certificate challenge. Certificates are kept in the `caddy-data` volume.

## own-cert

`CADDY_CERT_FILE` (PEM, full chain) and `CADDY_KEY_FILE` (PEM private key) name files on the host. They are
mounted read-only into Caddy as secrets. The setup's `check` step fails, naming the file, when either is missing or
unreadable, and Caddy validates the generated `deploy/Caddyfile`. Renew by replacing the files and running
`docker compose -f deploy/compose.yaml restart caddy`.

## own-proxy

Your proxy forwards to `PUBLISH_ADDR:<port>` (default `127.0.0.1`). Set `<APP>_TRUSTED_PROXIES` to the proxy's
addresses (IPs or CIDRs; `*` and `0.0.0.0/0` are refused) and make the proxy:

- terminate TLS for the host of `<APP>_PUBLIC_URL` and pass the original `Host`;
- set `X-Forwarded-For` and `X-Forwarded-Proto: https`;
- not buffer responses of `/mcp` (streamed answers) and allow request bodies of at least 4 MiB there;
- keep `Authorization` and cookies untouched.

Example (nginx):

```nginx
location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-For $remote_addr;
    proxy_set_header X-Forwarded-Proto https;
    proxy_buffering off;
    client_max_body_size 16m;
}
```

## HSTS and headers

When `<APP>_PUBLIC_URL` is not a loopback address the app sends `Strict-Transport-Security:
max-age=31536000; includeSubDomains` and secure cookies, so serve the host (and its subdomains) only over HTTPS.
Caddy removes its `Server` header and limits request bodies (`MaxBody` of the setup configuration); the app sets
its own content security policy and limits.