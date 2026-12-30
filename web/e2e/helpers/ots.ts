import { createHash, randomBytes } from 'node:crypto';
import * as http from 'node:http';
import type { AddressInfo } from 'node:net';

/**
 * Fake OpenTimestamps calendar and fake Bitcoin block explorer on 127.0.0.1
 * (docs/specs/fetta-7.md §4.2, §4.3, §5), and a reader of the proofs written
 * from the same description of the format.
 */

const MAGIC = Buffer.from('004f70656e54696d657374616d7073000050726f6f6600bf89e2e884e89294', 'hex');
const BITCOIN_TAG = '0588960d73d71901';
const PENDING_TAG = '83dfe30d2ef90c8e';
const APPEND = 0xf0;
const PREPEND = 0xf1;
const SHA256 = 0x08;
const FORK = 0xff;

const sha256 = (data: Buffer): Buffer => createHash('sha256').update(data).digest();

/** Unsigned LEB128. */
function varuint(value: number): Buffer {
  const out: number[] = [];
  let rest = value;
  do {
    const low = rest % 128;
    rest = Math.floor(rest / 128);
    out.push(rest > 0 ? low + 128 : low);
  } while (rest > 0);
  return Buffer.from(out);
}

const varbytes = (data: Buffer): Buffer => Buffer.concat([varuint(data.length), data]);
const operation = (tag: number, data: Buffer): Buffer =>
  Buffer.concat([Buffer.from([tag]), varbytes(data)]);
const attestation = (tag: string, payload: Buffer): Buffer =>
  Buffer.concat([Buffer.from([0]), Buffer.from(tag, 'hex'), varbytes(payload)]);

// ---------- reading a proof ----------

export interface ProofAttestation {
  /** The value it is about: for Bitcoin the Merkle root, in the order of the header. */
  message: string;
  kind: 'bitcoin' | 'pending' | 'unknown';
  height?: number;
  uri?: string;
}

/** Reads a detached `.ots` file: the digest it starts from and its attestations. */
export function readProof(file: Buffer): { digest: string; attestations: ProofAttestation[] } {
  let at = 0;
  const take = (n: number): Buffer => {
    if (at + n > file.length) throw new Error('the proof ends too early');
    at += n;
    return file.subarray(at - n, at);
  };
  const number = (): number => {
    for (let value = 0, unit = 1; ; unit *= 128) {
      const byte = take(1)[0]!;
      value += (byte & 0x7f) * unit;
      if (byte < 0x80) return value;
    }
  };
  const attestations: ProofAttestation[] = [];
  const branch = (tag: number, message: Buffer): void => {
    if (tag === 0) {
      const name = take(8).toString('hex');
      const length = number();
      const end = at + length;
      const found: ProofAttestation = { message: message.toString('hex'), kind: 'unknown' };
      if (name === BITCOIN_TAG) Object.assign(found, { kind: 'bitcoin', height: number() });
      else if (name === PENDING_TAG)
        Object.assign(found, { kind: 'pending', uri: take(number()).toString('utf8') });
      else take(length);
      if (at !== end) throw new Error('wrong length of an attestation');
      attestations.push(found);
    } else if (tag === APPEND) tree(Buffer.concat([message, take(number())]));
    else if (tag === PREPEND) tree(Buffer.concat([take(number()), message]));
    else if (tag === SHA256) tree(sha256(message));
    else throw new Error(`operation ${tag} in the proof`);
  };
  const tree = (message: Buffer): void => {
    let tag = take(1)[0]!;
    for (; tag === FORK; tag = take(1)[0]!) branch(take(1)[0]!, message);
    branch(tag, message);
  };

  if (!take(MAGIC.length).equals(MAGIC)) throw new Error('wrong header of the proof');
  if (!take(2).equals(Buffer.from([1, SHA256]))) throw new Error('wrong version or digest');
  const digest = take(32);
  tree(digest);
  if (at !== file.length) throw new Error('bytes after the proof');
  return { digest: digest.toString('hex'), attestations };
}

// ---------- fake servers ----------

interface Block {
  hash: string;
  header: Buffer;
}

export interface OtsRequest {
  /** «METHOD /path», for example `POST /calendar/digest`. */
  line: string;
  body: Buffer;
}

/**
 * One server with the calendar at `/calendar` and the explorer at `/explorer`.
 * Both can be switched off (the connection is closed without an answer). The
 * calendar answers 404 to the upgrades until `confirmAt` is called.
 */
export class FakeOts {
  calendarUp = true;
  explorerUp = true;
  /** Every request received, also while switched off. */
  readonly requests: OtsRequest[] = [];
  private height?: number;
  private blockTime = 0;
  private readonly commitments = new Set<string>();
  private readonly blocks = new Map<number, Block>();
  private readonly server = http.createServer((req, res) => {
    const chunks: Buffer[] = [];
    req.on('data', (chunk: Buffer) => chunks.push(chunk));
    req.on('end', () => this.answer(req, res, Buffer.concat(chunks)));
  });

  /** Starts on a free port of 127.0.0.1. */
  static async start(): Promise<FakeOts> {
    const fake = new FakeOts();
    await new Promise<void>((resolve, reject) => {
      fake.server.once('error', reject);
      fake.server.listen(0, '127.0.0.1', resolve);
    });
    return fake;
  }

  async stop(): Promise<void> {
    this.server.closeAllConnections();
    await new Promise<void>((resolve) => this.server.close(() => resolve()));
  }

  private get origin(): string {
    return `http://127.0.0.1:${(this.server.address() as AddressInfo).port}`;
  }

  get calendarURL(): string {
    return `${this.origin}/calendar`;
  }

  get explorerURL(): string {
    return `${this.origin}/explorer`;
  }

  /** Environment of a server that uses only this calendar and this explorer. */
  get env(): Record<string, string> {
    return {
      SCRINIUM_OTS_CALENDARS: this.calendarURL,
      SCRINIUM_BITCOIN_EXPLORERS: this.explorerURL,
    };
  }

  /** From now on the upgrades end in the block `height`, mined at `time`. */
  confirmAt(height: number, time: Date): void {
    this.height = height;
    this.blockTime = Math.floor(time.getTime() / 1000);
  }

  /** Lines of the requests to one of the two services. */
  linesTo(service: 'calendar' | 'explorer'): string[] {
    return this.requests.map((r) => r.line).filter((line) => line.includes(` /${service}/`));
  }

  private answer(req: http.IncomingMessage, res: http.ServerResponse, body: Buffer): void {
    const url = req.url ?? '';
    this.requests.push({ line: `${req.method} ${url}`, body });
    const up = url.startsWith('/calendar/') ? this.calendarUp : this.explorerUp;
    if (!up) {
      req.socket.destroy();
      return;
    }
    const answer = this.route(req.method ?? '', url, body);
    res.writeHead(answer ? 200 : 404, { 'Content-Type': 'application/octet-stream' });
    res.end(answer ?? 'Not found');
  }

  private route(method: string, url: string, body: Buffer): Buffer | string | undefined {
    if (method === 'POST' && url === '/calendar/digest' && body.length === 32) {
      return this.stamp(body);
    }
    if (method !== 'GET') return undefined;
    const upgrade = /^\/calendar\/timestamp\/([0-9a-f]{64})$/.exec(url);
    if (upgrade) return this.upgrade(upgrade[1]!);
    const height = /^\/explorer\/block-height\/(\d+)$/.exec(url);
    if (height) return this.blocks.get(Number(height[1]))?.hash;
    const header = /^\/explorer\/block\/([0-9a-f]{64})\/header$/.exec(url);
    if (header) {
      const block = [...this.blocks.values()].find((b) => b.hash === header[1]);
      return block?.header.toString('hex');
    }
    return undefined;
  }

  /** `append nonce, sha256`, then a pending attestation with the address of the calendar. */
  private stamp(digest: Buffer): Buffer {
    const nonce = randomBytes(16);
    this.commitments.add(sha256(Buffer.concat([digest, nonce])).toString('hex'));
    return Buffer.concat([
      operation(APPEND, nonce),
      Buffer.from([SHA256]),
      attestation(PENDING_TAG, varbytes(Buffer.from(this.calendarURL, 'utf8'))),
    ]);
  }

  /** The path from the commitment to the Merkle root of the block, which now exists. */
  private upgrade(commitment: string): Buffer | undefined {
    if (this.height === undefined || !this.commitments.has(commitment)) return undefined;
    const sibling = sha256(Buffer.from('synthetic transaction'));
    const root = sha256(sha256(Buffer.concat([sibling, Buffer.from(commitment, 'hex')])));
    this.blocks.set(this.height, this.mine(root));
    return Buffer.concat([
      operation(PREPEND, sibling),
      Buffer.from([SHA256, SHA256]),
      attestation(BITCOIN_TAG, varuint(this.height)),
    ]);
  }

  private mine(root: Buffer): Block {
    const header = Buffer.alloc(80);
    header.writeUInt32LE(4, 0);
    header.fill(0x11, 4, 36);
    root.copy(header, 36);
    header.writeUInt32LE(this.blockTime, 68);
    header.writeUInt32LE(0x1d00ffff, 72);
    header.writeUInt32LE(42, 76);
    return { header, hash: sha256(sha256(header)).reverse().toString('hex') };
  }
}
