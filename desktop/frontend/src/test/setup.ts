import { vi } from 'vitest';
// jsdom does not implement form-associated custom elements. Real Material behavior is covered by Playwright.
vi.mock('@material/web/switch/switch.js', () => ({}));
vi.mock('@material/web/checkbox/checkbox.js', () => ({}));
vi.mock('@material/web/button/filled-tonal-button.js', () => ({}));
import '@testing-library/jest-dom/vitest';

class ResizeObserverMock {
  observe() {}
  unobserve() {}
  disconnect() {}
}

Object.defineProperty(globalThis, 'ResizeObserver', {
  configurable: true,
  value: ResizeObserverMock,
});
