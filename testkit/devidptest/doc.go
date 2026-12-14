//go:build !webmcpkit_production

// Package devidptest is the development OpenID provider for an app's tests, demos and development tools.
// Start runs it in-process for one test (fixed test people, Tamper and ForeignKey for relying-party
// checks); New makes one with the app's own issuer address, people and clock, served wherever the app
// wants; SignIn signs a person in to a kit app and returns the session cookie without testing.TB.
//
// The provider signs in anyone who picks a person. New and Start accept only loopback addresses, and every
// file of the package carries the build constraint !webmcpkit_production: the kit's image and build tasks
// build the app with -tags embedweb,webmcpkit_production, so a production binary that imports this package
// does not compile.
//
// Allowed imports: any kit package; imported by tests, test helpers, demos and development tools, never by
// an app's production packages.
package devidptest
