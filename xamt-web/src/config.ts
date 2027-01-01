const IS_HTTPS = typeof window !== 'undefined' && window.location.protocol === 'https:';
const DEFAULT_HOST = typeof window !== 'undefined' ? window.location.hostname : '127.0.0.1';
const ORIGIN = typeof window !== 'undefined' ? window.location.origin.replace(/\/+$/, '') : '';

function cleanUrl(raw: string | undefined): string {
  return String(raw ?? '').trim().replace(/\/+$/, '');
}

function isBlockedMixedContent(url: string): boolean {
  if (!IS_HTTPS) return false;
  try {
    const parsed = new URL(url);
    return (
      parsed.protocol === 'http:' &&
      parsed.hostname !== 'localhost' &&
      parsed.hostname !== '127.0.0.1'
    );
  } catch {
    return false;
  }
}

function resolveBase(
  envVal: string | undefined,
  httpsFallback: string,
  httpPort: number,
): string {
  const fromEnv = cleanUrl(envVal);
  if (fromEnv && !isBlockedMixedContent(fromEnv)) return fromEnv;
  if (IS_HTTPS) return cleanUrl(httpsFallback || ORIGIN);
  return `http://${DEFAULT_HOST}:${httpPort}`;
}

export const XAMT_API_BASE = resolveBase(import.meta.env.VITE_XAMT_API_URL, ORIGIN, 4002);
export const MESSAGING_BASE = resolveBase(import.meta.env.VITE_MESSAGING_URL, ORIGIN, 4003);
export const NOTIFICATION_BASE = resolveBase(
  import.meta.env.VITE_NOTIFICATION_BASE_URL,
  ORIGIN,
  4005,
);
export const STORAGE_BASE = resolveBase(
  import.meta.env.VITE_STORAGE_URL,
  'https://storage.amjil.net',
  5000,
);
export const IME_BASE = resolveBase(
  import.meta.env.VITE_IME_BASE_URL,
  'https://ime.amjil.net',
  3003,
);
