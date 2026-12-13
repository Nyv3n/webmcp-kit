// Package allowlist decides who may sign in, guards the last admin and runs revoke hooks when access ends.
//
// Allowed imports: the standard library, pinned third-party modules and the core packages (auth/token, auth/secretbox, config, logx).
package allowlist
