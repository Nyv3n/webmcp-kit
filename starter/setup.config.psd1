# How the kit's setup script (webmcp-kit/tooling/setup/setup.ps1) sets this app up. Keep setup.config.sh in step.
@{
  # Docker network between Caddy and the app; the app trusts forwarded headers only from it (acme, own-cert).
  ProxySubnet = '172.31.250.0/24'
  # Port of the development identity provider in local-oidc mode (loopback only). Each app on one machine needs its
  # own (e.g. 8496 for a second app); the setup refuses a port that is in use.
  DevidpPort  = 8495
  # Largest request body Caddy passes on.
  MaxBody     = '16MB'
  # App settings asked in team mode besides the kit's: @{ Name = 'APP_X'; Prompt = 'Question'; Default = '' }
  Settings    = @()
}
