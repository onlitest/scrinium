import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { Bytes, toBase64Url } from '../../core/crypto';
import { QrCodeComponent } from '../../shared/qr-code.component';

/**
 * Text encoded in the QR code of the recovery sheet:
 * `scrinium-recovery:v1:<year label>:<recovery private key>:<epoch key>`, both
 * keys as unpadded base64url of their 32 bytes. The same keys are printed as
 * 24 + 24 BIP-39 Italian words as a fallback.
 */
export function recoveryQrText(label: string, recoveryPrivateKey: Bytes, epochKey: Bytes): string {
  return `scrinium-recovery:v1:${label}:${toBase64Url(recoveryPrivateKey)}:${toBase64Url(epochKey)}`;
}

/** «ABCDEFGH» → «ABCD-EFGH». */
export function formatCheckCode(code: string): string {
  return code.length === 8 ? `${code.slice(0, 4)}-${code.slice(4)}` : code;
}

/**
 * The printable recovery sheet of a school year (US-10): QR (error
 * correction H), the two word lists, the check code and the custody notice.
 */
@Component({
  selector: 'app-recovery-sheet',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [QrCodeComponent],
  templateUrl: './recovery-sheet.component.html',
  styleUrl: './recovery-sheet.component.scss',
})
export class RecoverySheetComponent {
  /** School name and code printed in the header. */
  readonly school = input<{ name: string; code: string } | null>(null);
  /** Year label, e.g. 2026/2027. */
  readonly label = input.required<string>();
  /** QR content, see {@link recoveryQrText}. */
  readonly qrText = input.required<string>();
  /** 24 words of the recovery private key. */
  readonly recoveryWords = input.required<string[]>();
  /** 24 words of the epoch key. */
  readonly epochWords = input.required<string[]>();
  /** 8-character check code. */
  readonly checkCode = input.required<string>();

  protected readonly formattedCode = computed(() => formatCheckCode(this.checkCode()));
}
