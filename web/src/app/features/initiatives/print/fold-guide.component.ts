import { ChangeDetectionStrategy, Component } from '@angular/core';

/**
 * How to close a slip: the sheet halfway through the Z fold, with the name in
 * front, then the closed slip with the staples parallel to its edges.
 */
@Component({
  selector: 'app-fold-guide',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <svg
      viewBox="2 0 190 104"
      role="img"
      aria-label="Piega il tagliando a Z con il nome all'esterno e pinza i quattro angoli"
    >
      <!-- The three panels, from the back to the front. -->
      <g class="paper">
        <path d="M24.7 67.5L82.6 60V20L24.7 27.5Z" fill="#fff" />
        <path
          class="lines"
          d="M33.4 33.4L76.8 27.8M50.7 38.1L76.8 34.8M60.6 43.9L76.8 41.8M64.1 50.4L76.8 48.8"
        />
        <path d="M60.9 90.4L24.7 67.5V27.5L60.9 50.4Z" fill="#e4e4e4" />
        <path d="M8 96L60.9 90.4V50.4L8 56Z" fill="#f1dfb8" />
      </g>
      <text transform="translate(34.4 77.2) skewY(-6)">NOME</text>
      <path class="arrow" d="M98 72.6H111V69L119 74L111 79V75.4H98Z" />
      <!-- The closed slip. -->
      <path class="edge" d="M129 98H185V53" />
      <g class="paper"><path d="M127 50H183V96H127Z" fill="#f1dfb8" /></g>
      <text x="155" y="76">NOME</text>
      <path class="staples" d="M131 54.5H143M167 54.5H179M131 91.5H143M167 91.5H179" />
      <text x="48" y="10">1 · Piega a Z</text>
      <text x="155" y="10">2 · Pinza i 4 angoli</text>
      <text class="note" x="155" y="36">fuori solo il nome</text>
    </svg>
  `,
  styles: `
    svg {
      display: block;
      width: 100%;
    }
    .paper {
      stroke: #111;
      stroke-width: 1.1;
      stroke-linejoin: round;
    }
    .lines {
      fill: none;
      stroke: #888;
      stroke-width: 1.6;
    }
    .edge {
      fill: none;
      stroke: #111;
      stroke-width: 0.9;
    }
    .arrow {
      fill: var(--accent);
    }
    .staples {
      stroke: var(--danger);
      stroke-width: 2.4;
      stroke-linecap: round;
    }
    text {
      font-family: var(--font);
      font-size: 8.5px;
      font-weight: 700;
      text-anchor: middle;
    }
    .note {
      font-weight: 400;
    }
  `,
})
export class FoldGuideComponent {}
