import './fonts.css';
import './app.css';
import './projector.css';
import { mount } from 'svelte';
import App from './App.svelte';

const app = mount(App, { target: document.getElementById('app')! });
export default app;

// Installable app with an offline shell for participants (see sw.ts). Only
// in production builds, and only where service workers are allowed.
if (import.meta.env.PROD && 'serviceWorker' in navigator && window.isSecureContext) {
  window.addEventListener('load', () => {
    navigator.serviceWorker.register('/sw.js', { scope: '/' }).catch(() => {
      /* the app works without it */
    });
  });
}
