import { HttpClient, HttpResponse } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { firstValueFrom } from 'rxjs';

/** Native save binding: resolves false when the user cancels the dialog. */
type SaveFileBinding = (filename: string, contentBase64: string) => Promise<boolean>;

/** Shape of the Wails bindings the desktop app exposes at `window.go`. */
interface WailsBindings {
  main?: {
    Desktop?: {
      SaveFile?: unknown;
    };
  };
}

type WailsWindow = Window & { go?: WailsBindings };

/** Bytes encoded per `String.fromCharCode` call: keeps the argument list small. */
const BASE64_CHUNK = 0x8000;

/** Encodes bytes as standard base64 with padding, in chunks so large files are safe. */
function toBase64(bytes: Uint8Array): string {
  let binary = '';
  for (let i = 0; i < bytes.length; i += BASE64_CHUNK) {
    binary += String.fromCharCode(...bytes.subarray(i, i + BASE64_CHUNK));
  }
  return btoa(binary);
}

/** The plain `filename` of a `Content-Disposition` header, or null. */
function attachmentName(header: string | null): string | null {
  const match = /;\s*filename="?([^";]+)"?/i.exec(header ?? '');
  return match ? match[1].trim() : null;
}

/** Saves a Blob through a temporary, hidden `<a download>`, then drops it. */
function clickDownload(blob: Blob, filename: string): void {
  const objectUrl = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = objectUrl;
  link.download = filename;
  link.style.display = 'none';
  document.body.appendChild(link);
  try {
    link.click();
  } finally {
    link.remove();
    URL.revokeObjectURL(objectUrl);
  }
}

/**
 * Saves a same-origin file to the user's disk.
 *
 * In the desktop app (Wails) `<a download>` does nothing, so the Go side binds
 * `Desktop.SaveFile(filename, contentBase64)` (exposed as
 * `window.go.main.Desktop.SaveFile`), which opens the native save dialog and
 * writes the bytes. In a browser the file is saved through a temporary
 * `<a download>` pointing at an object URL. Download links keep `href` and
 * `download` and call `save()` only when `native` is true.
 */
@Injectable({ providedIn: 'root' })
export class DownloadService {
  private readonly http = inject(HttpClient);
  private readonly saveFile: SaveFileBinding | null = DownloadService.binding();

  /** True when the desktop app offers a native save dialog. */
  readonly native = this.saveFile !== null;

  /**
   * Fetches `url` (same origin) and saves it as `filename`. Rejects on a
   * non-2xx response or when the native save fails.
   */
  async save(url: string, filename: string): Promise<'saved' | 'cancelled'> {
    const buffer = await firstValueFrom(this.http.get(url, { responseType: 'arraybuffer' }));
    if (this.saveFile) {
      const saved = await this.saveFile(filename, toBase64(new Uint8Array(buffer)));
      return saved ? 'saved' : 'cancelled';
    }
    clickDownload(new Blob([buffer]), filename);
    return 'saved';
  }

  /**
   * Fetches a document that the server sends as an attachment (e.g. a PDF
   * report) and saves it with the name of the `Content-Disposition` header, or
   * `fallbackName` without one. Rejects like {@link save}.
   */
  async saveAttachment(url: string, fallbackName: string): Promise<'saved' | 'cancelled'> {
    return this.saveResponse(
      await firstValueFrom(
        this.http.get(url, { responseType: 'arraybuffer', observe: 'response' }),
      ),
      fallbackName,
    );
  }

  /** Saves an attachment already received, like {@link saveAttachment}. */
  saveResponse(
    response: HttpResponse<ArrayBuffer>,
    fallbackName: string,
  ): Promise<'saved' | 'cancelled'> {
    return this.saveContent(
      new Uint8Array(response.body ?? new ArrayBuffer(0)),
      attachmentName(response.headers.get('Content-Disposition')) ?? fallbackName,
      response.headers.get('Content-Type') ?? 'application/octet-stream',
    );
  }

  /**
   * Saves content generated in the browser (e.g. a CSV) as `filename`, with
   * no network request: natively through `Desktop.SaveFile`, otherwise as a
   * Blob of type `mime` through a temporary `<a download>`. Rejects when the
   * native save fails.
   */
  async saveContent(
    content: Uint8Array,
    filename: string,
    mime: string,
  ): Promise<'saved' | 'cancelled'> {
    if (this.saveFile) {
      const saved = await this.saveFile(filename, toBase64(content));
      return saved ? 'saved' : 'cancelled';
    }
    clickDownload(new Blob([new Uint8Array(content)], { type: mime }), filename);
    return 'saved';
  }

  /** Reads the Wails binding, if present, when the service is created. */
  private static binding(): SaveFileBinding | null {
    const saveFile = (window as WailsWindow).go?.main?.Desktop?.SaveFile;
    return typeof saveFile === 'function' ? (saveFile as SaveFileBinding) : null;
  }
}
