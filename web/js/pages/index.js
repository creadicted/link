import {home} from './home.js';
import {inbox} from './inbox.js';
import {projects} from './projects.js';
import {plan} from './plan.js';
import {p} from './project.js';
import {v} from './views.js';
import {i} from './issue.js';
import {m} from './milestone.js';
import {setup} from './setup.js';

// Each page takes the route parts after its name and returns {top, body, wide}.
export const pages = {home, inbox, projects, plan, p, v, i, m, setup};
