import { mount } from 'svelte';

import './layout.css';
import ReleaseNotes from './release-notes.svelte';
import ResourceMenus from './resource-menus.svelte';
import TableContracts from './table-contracts.svelte';

document.documentElement.classList.toggle('dark', matchMedia('(prefers-color-scheme: dark)').matches);
const target = document.getElementById('app');
if (!target) throw new Error('Missing conformance root');
if (new URLSearchParams(location.search).get('scenario') === 'tables') mount(TableContracts, { target });
else if (new URLSearchParams(location.search).get('scenario') === 'release-notes') mount(ReleaseNotes, { target });
else mount(ResourceMenus, { target });
