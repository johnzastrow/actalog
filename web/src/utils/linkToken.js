/**
 * Takes the token out of an emailed link such as /reset-password#token=abc.
 * The token is in the URL fragment so that it never reaches server logs. It is
 * also removed from the address bar, which keeps it out of the browser history.
 * @returns {string} the token, or '' if the link has none
 */
export function takeLinkToken() {
  const token = new URLSearchParams(window.location.hash.slice(1)).get('token') || ''
  if (token) {
    window.history.replaceState(window.history.state, '', window.location.pathname)
  }
  return token
}
