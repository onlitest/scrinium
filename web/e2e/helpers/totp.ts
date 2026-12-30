import { createHmac } from 'node:crypto';

/** RFC 6238 parameters used by Scrinium: SHA-1, 6 digits, 30-second steps. */
export const TOTP_STEP_SECONDS = 30;
const DIGITS = 6;
const BASE32_ALPHABET = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567';

/** Decodes RFC 4648 base32 (case-insensitive; spaces, hyphens and padding ignored). */
export function base32Decode(input: string): Buffer {
  const clean = input.toUpperCase().replace(/[\s=-]/g, '');
  let bits = 0;
  let value = 0;
  const out: number[] = [];
  for (const ch of clean) {
    const idx = BASE32_ALPHABET.indexOf(ch);
    if (idx < 0) throw new Error(`invalid base32 character: ${ch}`);
    value = (value << 5) | idx;
    bits += 5;
    if (bits >= 8) {
      out.push((value >>> (bits - 8)) & 0xff);
      bits -= 8;
    }
  }
  return Buffer.from(out);
}

/** Time step (counter) for a given Unix time in milliseconds. */
export function totpStep(nowMs: number = Date.now()): number {
  return Math.floor(nowMs / 1000 / TOTP_STEP_SECONDS);
}

/** HOTP (RFC 4226) value for a counter. */
export function hotp(secret: Buffer, counter: number): string {
  const msg = Buffer.alloc(8);
  msg.writeBigUInt64BE(BigInt(counter));
  const mac = createHmac('sha1', secret).update(msg).digest();
  const offset = mac[mac.length - 1] & 0x0f;
  const bin =
    ((mac[offset] & 0x7f) << 24) |
    ((mac[offset + 1] & 0xff) << 16) |
    ((mac[offset + 2] & 0xff) << 8) |
    (mac[offset + 3] & 0xff);
  return String(bin % 10 ** DIGITS).padStart(DIGITS, '0');
}

/** TOTP code for a base32 secret at a time step (default: now). */
export function totp(base32Secret: string, step: number = totpStep()): string {
  return hotp(base32Decode(base32Secret), step);
}

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

/**
 * Returns a code for a time step strictly greater than `lastUsedStep`, waiting
 * for the next 30-second window if needed (the server rejects a code that was
 * already used successfully). Also avoids handing out a code in the last
 * 2 seconds of its window.
 */
export async function freshTotp(
  base32Secret: string,
  lastUsedStep: number | undefined,
): Promise<{ code: string; step: number }> {
  for (;;) {
    const now = Date.now();
    const step = totpStep(now);
    const msLeft = (step + 1) * TOTP_STEP_SECONDS * 1000 - now;
    if ((lastUsedStep === undefined || step > lastUsedStep) && msLeft > 2000) {
      return { code: totp(base32Secret, step), step };
    }
    await sleep(msLeft + 250);
  }
}
