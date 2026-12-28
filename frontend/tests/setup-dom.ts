import {GlobalRegistrator} from '@happy-dom/global-registrator';
import {notifyManager} from '@tanstack/react-query';

// Keep Bun's native timers so jest.useFakeTimers()/useRealTimers() stay in sync across suites.
const nativeTimers = {
  setTimeout: globalThis.setTimeout,
  clearTimeout: globalThis.clearTimeout,
  setInterval: globalThis.setInterval,
  clearInterval: globalThis.clearInterval,
};

GlobalRegistrator.register({url: 'https://gate.invalid'});
Object.assign(globalThis, nativeTimers);
notifyManager.setScheduler(queueMicrotask);

Object.defineProperty(window, 'matchMedia', {
  value: (query: string) => ({
    matches: false,
    media: query,
    onchange: null,
    addListener: () => {},
    removeListener: () => {},
    addEventListener: () => {},
    removeEventListener: () => {},
    dispatchEvent: () => false,
  }),
  writable: true,
});
