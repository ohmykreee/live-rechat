import { mount } from 'svelte';
import '../app.css';
import './overlay.css';
import Overlay from './Overlay.svelte';

const target = document.getElementById('app');
const prefersDark = window.matchMedia('(prefers-color-scheme: dark)').matches;
document.documentElement.classList.toggle('dark', prefersDark);
document.documentElement.style.colorScheme = prefersDark ? 'dark' : 'light';

const app = mount(Overlay, { target: target! });
export default app;
