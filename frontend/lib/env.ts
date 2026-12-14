export const env = {
  isDevelopment: (): boolean => import.meta.env.DEV,
  getWebSocketUrl: (): string => {
    const url = new URL('/ws', window.location.origin);
    url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:';
    return url.toString().replace(/\/$/, '');
  },
} as const;
