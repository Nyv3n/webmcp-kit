// Entry of the web app: the kit's stylesheets in their order, then the app's own, then the app.
import '@webmcp-kit/ui/styles/tokens.css';
import '@webmcp-kit/ui/styles/base.css';
import '@webmcp-kit/ui/styles/components.css';
import './app.css';
import { mount } from 'svelte';
import App from './App.svelte';

const target = document.getElementById('app');
if (!target) throw new Error('missing #app element');
export default mount(App, { target });
