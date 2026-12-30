import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { encode } from 'uqr';

/** QR error-correction level. */
export type QrErrorCorrection = 'L' | 'M' | 'Q' | 'H';

/**
 * Builds the SVG path of a QR code: one unit square per dark module, with a
 * quiet zone of `border` modules around it.
 */
export function qrPath(
  text: string,
  ecc: QrErrorCorrection,
  border = 4,
): { size: number; d: string } {
  const qr = encode(text, { ecc, border });
  const parts: string[] = [];
  qr.data.forEach((row, y) =>
    row.forEach((dark, x) => {
      if (dark) parts.push(`M${x} ${y}h1v1h-1z`);
    }),
  );
  return { size: qr.size, d: parts.join('') };
}

/**
 * Renders a QR code locally as inline SVG (no network, no data URL), so it
 * works under the strict Content-Security-Policy of the app.
 */
@Component({
  selector: 'app-qr-code',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <svg
      [attr.viewBox]="'0 0 ' + qr().size + ' ' + qr().size"
      role="img"
      [attr.aria-label]="label()"
      shape-rendering="crispEdges"
      xmlns="http://www.w3.org/2000/svg"
    >
      <rect [attr.width]="qr().size" [attr.height]="qr().size" fill="#fff" />
      <path [attr.d]="qr().d" fill="#000" />
    </svg>
  `,
  styles: `
    :host {
      display: inline-block;
      width: var(--qr-size, 12rem);
    }
    svg {
      display: block;
      width: 100%;
      height: auto;
    }
  `,
})
export class QrCodeComponent {
  /** Content encoded in the QR code. */
  readonly text = input.required<string>();
  /** Error-correction level (default M). */
  readonly ecc = input<QrErrorCorrection>('M');
  /** Accessible description of the image. */
  readonly label = input.required<string>();

  protected readonly qr = computed(() => qrPath(this.text(), this.ecc()));
}
