// Development-only page showing every component in light, dark and system themes. Not part of the package.
import '../styles/tokens.css';
import '../styles/base.css';
import '../styles/components.css';
import { mount } from 'svelte';
import Harness from './Harness.svelte';

const target = document.getElementById('app');
if (!target) throw new Error('missing #app element');
export default mount(Harness, { target });
