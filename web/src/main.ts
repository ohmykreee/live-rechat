import { mount } from 'svelte';
import './app.css';
import App from './App.svelte';
import Overlay from './overlay/Overlay.svelte';

const target = document.getElementById('app');
const isOverlay = window.location.pathname === '/overlay' || window.location.pathname.startsWith('/overlay/');

if (isOverlay) {
  document.documentElement.classList.add('dark');
  document.body.classList.add('overlay-body');
}

const component = isOverlay ? Overlay : App;
const app = mount(component, { target: target! });
export default app;
