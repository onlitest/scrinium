/**
 * Returns `path` if it is a same-origin path (a single leading `/`), else
 * `fallback`. Guards against open redirects through `return_to`.
 */
export function safeReturnPath(path: string | null | undefined, fallback = '/dashboard'): string {
  if (!path || !path.startsWith('/') || path.startsWith('//') || path.startsWith('/\\')) {
    return fallback;
  }
  return path;
}
