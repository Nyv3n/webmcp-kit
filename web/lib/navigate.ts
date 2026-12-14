// navigate leaves the single-page app for a server route (for example the sign-in flow); one place, so tests
// can replace it.
export function navigate(url: string): void {
  window.location.assign(url);
}
