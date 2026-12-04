// Small pieces used all over the page: icons, the coloured dot of a
// project, the name in the top bar, and code in texts.

import { html, cls } from "./preact.js";
import { t } from "./texts.js";
import { monogram, personName, personTitle } from "./state.js";

// The line icons. The shapes are drawn here, so the page needs no icon font
// and no image files. Each is a function, so every use gets its own nodes.
const ICONS = {
  // a clock: the card is past its due date
  clock: () => html`<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3.5 2"/>`,
  // filter menu: one's own cards
  person: () => html`<circle cx="12" cy="8" r="3.6"/><path d="M5 20c.9-3.7 3.6-5.6 7-5.6s6.1 1.9 7 5.6"/>`,
  // top bar: filters, search, the history of the boards
  filter: () => html`<path d="M4 5.5h16l-6.2 7.2V18l-3.6 1.8v-7.1z"/>`,
  search: () => html`<circle cx="11" cy="11" r="6.5"/><path d="m16 16 4.5 4.5"/>`,
  history: () => html`<path d="M3.5 12a8.5 8.5 0 1 0 2.6-6.1L3.5 8.4"/><path d="M3.5 3.8v4.6h4.6"/><path d="M12 7.5V12l3 2"/>`,
  // history rows: a card moved, appeared, went away, or was changed
  moved: () => html`<path d="M5 12h14M13 6l6 6-6 6"/>`,
  ranked: () => html`<path d="M8 19V5M4.5 8.5 8 5l3.5 3.5M16 5v14M12.5 15.5 16 19l3.5-3.5"/>`,
  added: () => html`<path d="M12 5v14M5 12h14"/>`,
  removed: () => html`<path d="M5 12h14"/>`,
  // a card went into the archive, or came back out of it; the first is
  // also the way into the archive in the menu
  archived: () => html`<rect x="3.5" y="4.5" width="17" height="4.5"/><path d="M5 9v10.5h14V9"/><path d="M12 11.5v5M9.5 14l2.5 2.5 2.5-2.5"/>`,
  restored: () => html`<rect x="3.5" y="4.5" width="17" height="4.5"/><path d="M5 9v10.5h14V9"/><path d="M12 17v-5M9.5 14.5 12 12l2.5 2.5"/>`,
  branch: () => html`<circle cx="6.5" cy="5.5" r="2"/><circle cx="6.5" cy="18.5" r="2"/><circle cx="17.5" cy="7.5" r="2"/><path d="M6.5 7.5v9M17.5 9.5c0 4.5-11 3-11 7"/>`,
  commit: () => html`<circle cx="12" cy="12" r="3.5"/><path d="M12 3v5.5M12 15.5V21"/>`,
  // the menu: bring a board level with its remote
  remote: () => html`<path d="M4 11a8 8 0 0 1 14-4.6l2 2.1"/><path d="M20 4v4.5h-4.5"/><path d="M20 13a8 8 0 0 1-14 4.6l-2-2.1"/><path d="M4 20v-4.5h4.5"/>`,
  // the fields of a card, in the panel: by name for the usual ones, else
  // by type (see fields.js)
  calendar: () => html`<rect x="4" y="5.5" width="16" height="14.5" rx="1.5"/><path d="M4 10h16M8.5 3.5v4M15.5 3.5v4"/>`,
  tag: () => html`<path d="M3.5 12.2V4.5a1 1 0 0 1 1-1h7.7l8.3 8.3-8.7 8.7z"/><circle cx="8.3" cy="8.3" r="1.2"/>`,
  link: () => html`<path d="M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1"/><path d="M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1"/>`,
  flag: () => html`<path d="M5 21V4"/><path d="M5 4h12l-2.5 4 2.5 4H5"/>`,
  size: () => html`<rect x="3" y="8" width="18" height="8" rx="1"/><path d="M7 8v3M11 8v4M15 8v3"/>`,
  number: () => html`<path d="M9.5 4 7.5 20M16.5 4l-2 16M4.5 9h15.5M4 15h15.5"/>`,
  check: () => html`<rect x="4" y="4" width="16" height="16" rx="2"/><path d="m8.5 12 2.5 2.5 5-5"/>`,
  // the field for one more person on a card: take what was typed
  ok: () => html`<path d="m5 12.5 4.5 4.5L19 7.5"/>`,
  text: () => html`<path d="M5 6h14M5 12h14M5 18h9"/>`,
  choice: () => html`<circle cx="12" cy="12" r="8"/><circle cx="12" cy="12" r="2.5"/>`,
  // the panel: change the fields of the card
  comment: () => html`<path d="M4 5h16v11H9l-5 4z"/>`,
  pencil: () => html`<path d="M4 20h4L19 9l-4-4L4 16z"/><path d="m13.5 6.5 4 4"/>`,
  // the state of a card: an agent's turn, or a question waiting for an answer
  queued: () => html`<path d="M7 4.5v15l11-7.5z"/>`,
  waiting: () => html`<path d="M9 9a3 3 0 1 1 4.2 2.75c-.75.33-1.2 1.05-1.2 1.85V14.5"/><path d="M12 18.5v.01"/>`,
  // the files of a card
  clip: () => html`<path d="m20 11.5-7.8 7.8a5 5 0 0 1-7.1-7.1l8.2-8.2a3.3 3.3 0 0 1 4.7 4.7l-8.2 8.2a1.7 1.7 0 0 1-2.4-2.4l7.6-7.6"/>`,
  file: () => html`<path d="M6 3h8l4 4v14H6z"/><path d="M14 3v4h4"/>`,
  // a bug: the card breaks a rule of the format
  bug: () => html`<ellipse cx="12" cy="14" rx="5" ry="6"/><path d="M9 8.6a3 3 0 0 1 6 0"/><path d="M9.5 5.5 8 3.5M14.5 5.5 16 3.5"/><path d="M7 12H3.5M7.2 16.5 4 18M17 12h3.5M16.8 16.5 20 18M12 9v11"/>`,
};

// Icon draws a small line icon. With a label it is an image with that
// name; without one, screen readers skip it.
export function Icon({ name, label = "" }) {
  const svg = html`<svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${ICONS[name]()}</svg>`;
  return label
    ? html`<span class=${"ic ic-" + name} title=${label} role="img" aria-label=${label}>${svg}</span>`
    : html`<span class=${"ic ic-" + name} aria-hidden="true">${svg}</span>`;
}

// Who draws a person as a monogram: two letters in a square, in ink for the
// user. An agent's square has a dashed line: a program, not a person. Name
// and address show when the pointer rests on it. With named, the name
// follows the square.
export const Who = ({ person, mine = false, agent = false, named = false }) => html`<span class=${cls("who", mine && "is-me", agent && "is-agent")}
  title=${personTitle(person) + (agent ? " · " + t.agent : "")}>
  <span class="who-mono" role=${named ? undefined : "img"} aria-label=${named ? undefined : personName(person)} aria-hidden=${named ? "true" : undefined}>${monogram(person)}</span>
  ${named && html`<span class="who-name">${personName(person)}</span>`}
</span>`;

// Dot is the colour of a project.
export const Dot = ({ colour }) => html`<span class="dot" aria-hidden="true" style=${{ background: colour }}></span>`;

// Brand draws the kardboard wordmark: the mark and the name, set in Zilla
// Slab Bold (SIL Open Font License) and turned into outlines (see
// output/branding), so the page needs no font for it. It takes the colour
// of the text, so it follows the theme. Where the bar is narrow, only the
// mark is shown (app.css).
const MARK = () => html`<path d="M2 2h6v28H2z"/><path fill-rule="evenodd" d="M24 2h6v28h-6C22 25 6 23 6 16S22 7 24 2ZM24 8C20 12 12 12 12 16s8 4 12 8Z"/>`;
const WORD = "M177.49 84.911L152.338 84.911L152.338 74.35L156.911 74.35L148.418 64.659L141.123 64.659L141.123 74.35L145.587 74.35L145.587 84.911L120.544 84.911L120.544 74.35L127.077 74.35L127.077 20.67L120 20.67L120 10L141.123 10L141.123 54.751L149.289 54.751L156.476 46.476L150.596 46.476L150.596 35.805L175.203 35.805L175.203 46.476L169.868 46.476L159.307 58.453L173.244 74.35L177.49 74.35ZM186.418 39.289Q192.842 36.676 197.143 35.751Q201.444 34.825 207.433 34.825Q215.381 34.825 221.152 38.963Q226.923 43.1 226.923 51.484L226.923 72.825Q226.923 76.636 230.298 76.636Q231.278 76.636 232.367 76.309L232.476 83.713Q228.229 86 223.656 86Q213.966 86 212.877 76.309L212.877 76.201Q210.808 79.903 206.943 82.951Q203.077 86 197.089 86Q191.754 86 186.854 82.842Q181.954 79.685 181.954 71.954Q181.954 62.917 189.195 59.977Q196.436 57.037 204.819 57.037Q209.501 57.037 212.877 57.473L212.877 55.84Q212.877 52.029 211.842 48.436Q210.808 44.842 204.819 44.842Q202.642 44.842 200.845 45.115Q199.049 45.387 197.307 46.258L195.456 53.226L184.241 52.029ZM212.877 64.877L212.877 64.223Q211.135 64.006 209.338 63.788Q207.542 63.57 205.799 63.57Q202.097 63.57 199.266 64.931Q196.436 66.292 196.436 70.321Q196.436 72.716 197.742 74.35Q199.049 75.983 202.206 75.983Q205.908 75.983 209.12 73.315Q212.332 70.648 212.877 64.877ZM268.298 35.152Q270.367 35.152 272.926 35.751Q275.484 36.35 277.989 37.874L280.166 55.077L269.496 56.275L267.645 47.891Q265.467 46.585 263.834 46.585Q261.438 46.585 259.642 48.436Q257.845 50.287 257.845 53.88L257.845 74.35L266.556 74.35L266.556 84.911L237.266 84.911L237.266 74.35L243.799 74.35L243.799 46.476L236.722 46.476L236.722 35.805L256.756 35.805L256.756 45.169Q257.954 40.923 260.622 38.037Q263.289 35.152 268.298 35.152ZM342.665 84.911L322.086 84.911L322.086 75.765Q320.017 80.011 315.989 83.006Q311.96 86 305.318 86Q295.628 86 290.074 79.358Q284.521 72.716 284.521 61.284Q284.521 50.287 289.966 42.556Q295.41 34.825 306.407 34.825Q312.395 34.825 316.206 37.221Q320.017 39.616 322.086 43.318L322.086 20.67L312.287 20.67L312.287 10L336.132 10L336.132 74.35L342.665 74.35ZM322.086 60.086L322.086 58.888Q322.086 52.791 318.874 49.361Q315.662 45.931 310.871 45.931Q306.189 45.931 302.65 49.415Q299.112 52.9 299.112 60.413Q299.112 67.49 302.378 71.192Q305.645 74.894 310.109 74.894Q315.662 74.894 318.874 70.212Q322.086 65.53 322.086 60.086ZM401.897 59.215Q401.897 70.103 396.181 78.052Q390.464 86 379.358 86Q368.143 86 363.57 77.507Q363.352 79.358 363.08 81.209Q362.808 83.06 362.481 84.911L348.436 84.911Q349.198 81.1 349.742 77.289Q350.287 73.479 350.287 69.777L350.287 20.67L343.754 20.67L343.754 10L364.332 10L364.332 45.169Q366.292 40.923 370.266 37.874Q374.241 34.825 380.883 34.825Q390.138 34.825 396.017 41.249Q401.897 47.673 401.897 59.215ZM387.307 60.413Q387.307 53.335 384.258 49.633Q381.209 45.931 376.201 45.931Q370.539 45.931 367.436 50.069Q364.332 54.206 364.332 59.65L364.332 60.848Q364.332 66.837 367.327 70.92Q370.321 75.003 375.874 75.003Q380.665 75.003 383.986 71.464Q387.307 67.926 387.307 60.413ZM458.951 60.413Q458.951 72.063 451.33 79.032Q443.708 86 431.948 86Q420.625 86 413.493 79.413Q406.361 72.825 406.361 60.957Q406.361 50.178 412.894 42.447Q419.427 34.716 432.711 34.716Q445.994 34.716 452.473 42.393Q458.951 50.069 458.951 60.413ZM444.47 59.977Q444.47 52.464 440.986 48.98Q437.501 45.496 432.493 45.496Q427.049 45.496 423.946 49.361Q420.842 53.226 420.842 60.195Q420.842 66.51 423.728 70.865Q426.613 75.221 432.384 75.221Q437.828 75.221 441.149 71.138Q444.47 67.054 444.47 59.977ZM468.533 39.289Q474.957 36.676 479.258 35.751Q483.559 34.825 489.547 34.825Q497.496 34.825 503.266 38.963Q509.037 43.1 509.037 51.484L509.037 72.825Q509.037 76.636 512.413 76.636Q513.393 76.636 514.481 76.309L514.59 83.713Q510.344 86 505.771 86Q496.08 86 494.991 76.309L494.991 76.201Q492.923 79.903 489.057 82.951Q485.192 86 479.203 86Q473.868 86 468.968 82.842Q464.069 79.685 464.069 71.954Q464.069 62.917 471.309 59.977Q478.55 57.037 486.934 57.037Q491.616 57.037 494.991 57.473L494.991 55.84Q494.991 52.029 493.957 48.436Q492.923 44.842 486.934 44.842Q484.756 44.842 482.96 45.115Q481.163 45.387 479.421 46.258L477.57 53.226L466.355 52.029ZM494.991 64.877L494.991 64.223Q493.249 64.006 491.453 63.788Q489.656 63.57 487.914 63.57Q484.212 63.57 481.381 64.931Q478.55 66.292 478.55 70.321Q478.55 72.716 479.857 74.35Q481.163 75.983 484.321 75.983Q488.023 75.983 491.235 73.315Q494.447 70.648 494.991 64.877ZM550.413 35.152Q552.481 35.152 555.04 35.751Q557.599 36.35 560.103 37.874L562.281 55.077L551.61 56.275L549.759 47.891Q547.582 46.585 545.948 46.585Q543.553 46.585 541.756 48.436Q539.96 50.287 539.96 53.88L539.96 74.35L548.67 74.35L548.67 84.911L519.381 84.911L519.381 74.35L525.914 74.35L525.914 46.476L518.837 46.476L518.837 35.805L538.871 35.805L538.871 45.169Q540.069 40.923 542.736 38.037Q545.404 35.152 550.413 35.152ZM624.779 84.911L604.201 84.911L604.201 75.765Q602.132 80.011 598.103 83.006Q594.074 86 587.433 86Q577.742 86 572.189 79.358Q566.636 72.716 566.636 61.284Q566.636 50.287 572.08 42.556Q577.524 34.825 588.521 34.825Q594.51 34.825 598.321 37.221Q602.132 39.616 604.201 43.318L604.201 20.67L594.401 20.67L594.401 10L618.246 10L618.246 74.35L624.779 74.35ZM604.201 60.086L604.201 58.888Q604.201 52.791 600.989 49.361Q597.777 45.931 592.986 45.931Q588.304 45.931 584.765 49.415Q581.226 52.9 581.226 60.413Q581.226 67.49 584.493 71.192Q587.759 74.894 592.223 74.894Q597.777 74.894 600.989 70.212Q604.201 65.53 604.201 60.086Z";
export const Brand = () => html`<h1 class="top-brand">
  <svg class="top-word" viewBox="0 0 631 96" height="19" fill="currentColor" role="img" aria-label="kardboard">
    <g transform="scale(3)">${MARK()}</g><path d=${WORD}/>
  </svg>
  <svg class="top-mark" viewBox="0 0 32 32" width="18" height="18" fill="currentColor" role="img" aria-label="kardboard">${MARK()}</svg>
</h1>`;

// code turns `like this` in a UI text into <code> elements.
export const code = (text) => text.split("`").map((part, i) => (i % 2 ? html`<code>${part}</code>` : part));
