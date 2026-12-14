# Registering the app with an OpenID Connect provider

People sign in through OpenID Connect. The app needs one client registration at your provider and three
settings (`<APP>` is the app's settings prefix, e.g. `DEMO`):

| Setting | Value |
|---|---|
| `<APP>_OIDC_ISSUER` | the provider's issuer URL (default `https://accounts.google.com`) |
| `<APP>_OIDC_CLIENT_ID` | the client id of the registration |
| `secrets/oidc_client_secret` | the client secret (the setup script writes the file; it is passed as `<APP>_OIDC_CLIENT_SECRET_FILE`) |

The redirect URI to register is always `<PUBLIC_URL>/auth/callback`, e.g. `https://app.example.com/auth/callback`.
`check-config` prints it when the client id is missing.

## Google

1. Google Cloud console → APIs and services → Credentials → Create credentials → OAuth client ID.
2. Application type **Web application**; authorised redirect URI `<PUBLIC_URL>/auth/callback`.
3. OAuth consent screen: scopes `openid`, `email`, `profile` only; for an internal workspace choose *Internal*.
4. Copy the client id into `<APP>_OIDC_CLIENT_ID` and the secret into the setup script's question.

Google sends `email_verified` for every account.

## Any other provider

The provider must publish discovery metadata at `<issuer>/.well-known/openid-configuration`, support the
authorization code flow with PKCE (S256), sign ID tokens with RS256 or ES256, and return the `email` and
`email_verified` claims for the `openid email profile` scopes.

- **Keycloak**: client type OpenID Connect, client authentication on, standard flow only, valid redirect URI as
  above; issuer `https://<host>/realms/<realm>`. Users need *Email verified* set, or the realm's
  *Verify email* action.
- **Microsoft Entra ID**: register a web app with the redirect URI; issuer
  `https://login.microsoftonline.com/<tenant>/v2.0`. Add the optional claim `email` to the ID token, and allow only
  accounts whose email the tenant verifies (Entra sends `email_verified` only when configured; without it sign-in is
  refused).
- **Authentik, Zitadel, Dex, GitLab**: a confidential OIDC client with the redirect URI; check in the provider's
  settings that it releases `email_verified`.

Sign-in is refused (and audited) when `email_verified` is not `true`, when the ID token's issuer, audience or
expiry do not match, or when the email is not on the app's allow-list. The first admins come from
`<APP>_ADMIN_EMAILS`; they add everyone else in the web app.

## Development provider

`scripts/setup.* --mode local-oidc` and `scripts/dev.* devidp` run the kit's development provider on loopback with
test people (alice is the admin, bob and carol are members, mallory has no verified email). It refuses to listen on
anything but a loopback address; never expose it.