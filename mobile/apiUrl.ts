/**
 * Picks the API address. Pure, so it can be tested.
 *
 * 1. EXPO_PUBLIC_API_URL, if set (required for release builds, e.g.
 *    https://api.example.com).
 * 2. In development only: the computer running the Expo dev server (from its
 *    host address, e.g. "192.168.1.5:8081"), on port 8080. So the app works
 *    on whatever Wi-Fi the laptop and phone share, with nothing to edit.
 */
export function resolveApiBaseUrl(opts: { envUrl?: string; hostUri?: string | null; isDev: boolean; apiPort?: string }): string {
  const env = opts.envUrl?.trim()
  if (env) return env.replace(/\/+$/, '')
  if (opts.isDev && opts.hostUri) {
    const host = opts.hostUri.split('/')[0].replace(/:\d+$/, '')
    return `http://${host}:${opts.apiPort ?? '8080'}`
  }
  if (opts.isDev) return `http://localhost:${opts.apiPort ?? '8080'}`
  throw new Error('EXPO_PUBLIC_API_URL is not set: a release build needs the HTTPS address of the Cartly API')
}

/**
 * The API stores image links with its own configured address, which may be
 * "localhost" on a developer's machine. A phone can't reach that, so in
 * development such links are pointed at the API address the app uses.
 */
export function resolveImageUrl(url: string | null | undefined, apiBaseUrl: string, isDev: boolean): string | undefined {
  if (!url) return undefined
  if (!isDev) return url
  return url.replace(/^https?:\/\/(localhost|127\.0\.0\.1)(:\d+)?(?=\/)/, apiBaseUrl)
}
