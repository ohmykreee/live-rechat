import { mount } from 'svelte';
import './app.css';
import './overlay/overlay.css';
import App from './App.svelte';
import Overlay from './overlay/Overlay.svelte';

const target = document.getElementById('app');
const isOverlay = window.location.pathname === '/overlay' || window.location.pathname.startsWith('/overlay/');
const prefersDark = window.matchMedia('(prefers-color-scheme: dark)').matches;
document.documentElement.classList.toggle('dark', prefersDark);
document.documentElement.style.colorScheme = prefersDark ? 'dark' : 'light';

if (isOverlay) {
  document.body.classList.add('overlay-body');
}

const component = isOverlay ? Overlay : App;
const app = mount(component, { target: target! });
export default app;
