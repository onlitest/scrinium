// Spec: docs/specs/fetta-2.md §5.5 (DownloadService.saveContent); fetta-1.md §5 (save()).
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { DownloadService } from './download.service';

type GoWindow = Window & { go?: unknown };
const win = window as GoWindow;

const FILENAME = 'utenze-laboratorio-2026-12-21.csv';
const MIME = 'text/csv;charset=utf-8';
const CSV = 'username\r\n00000-00000-00000-00000-000001\r\n';
const CSV_BYTES = new TextEncoder().encode(CSV);
const CSV_BASE64 = btoa(CSV);

// 0xfb 0xff 0xbf -> "+/+/", the trailing 0x00 forces "==" padding.
const BYTES_PADDED = new Uint8Array([0xfb, 0xff, 0xbf, 0x00]);
const BASE64_PADDED = '+/+/AA==';

const setBinding = (saveFile: unknown) => {
  win.go = { main: { Desktop: { SaveFile: saveFile } } };
};

describe('DownloadService.saveContent', () => {
  let httpMock: HttpTestingController;

  const create = (): DownloadService => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    httpMock = TestBed.inject(HttpTestingController);
    return TestBed.inject(DownloadService);
  };

  beforeEach(() => {
    delete win.go;
  });

  afterEach(() => {
    // No network request in either path.
    httpMock?.verify();
    delete win.go;
    vi.restoreAllMocks();
    document.querySelectorAll('a').forEach((a) => a.remove());
  });

  describe('with the native binding', () => {
    it('passes filename and padded standard base64 to SaveFile, without HTTP', async () => {
      const saveFile = vi.fn(() => Promise.resolve(true));
      setBinding(saveFile);
      const service = create();

      await expect(service.saveContent(BYTES_PADDED, 'x.bin', 'application/octet-stream')).resolves.toBe('saved');
      expect(saveFile).toHaveBeenCalledTimes(1);
      expect(saveFile).toHaveBeenCalledWith('x.bin', BASE64_PADDED);
      httpMock.expectNone(() => true);
    });

    it('encodes a CSV byte for byte', async () => {
      const saveFile = vi.fn(() => Promise.resolve(true));
      setBinding(saveFile);
      const service = create();

      await expect(service.saveContent(CSV_BYTES, FILENAME, MIME)).resolves.toBe('saved');
      expect(saveFile).toHaveBeenCalledWith(FILENAME, CSV_BASE64);
    });

    it('resolves "cancelled" when SaveFile resolves false', async () => {
      setBinding(vi.fn(() => Promise.resolve(false)));
      const service = create();
      await expect(service.saveContent(CSV_BYTES, FILENAME, MIME)).resolves.toBe('cancelled');
    });

    it('rejects when SaveFile rejects', async () => {
      setBinding(vi.fn(() => Promise.reject(new Error('disk full'))));
      const service = create();
      await expect(service.saveContent(CSV_BYTES, FILENAME, MIME)).rejects.toBeTruthy();
    });

    it('does not click any anchor', async () => {
      setBinding(vi.fn(() => Promise.resolve(true)));
      const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => undefined);
      const service = create();
      await service.saveContent(CSV_BYTES, FILENAME, MIME);
      expect(click).not.toHaveBeenCalled();
    });
  });

  describe('in a browser', () => {
    const OBJECT_URL = 'blob:http://localhost/0000-content';
    let origCreate: typeof URL.createObjectURL | undefined;
    let origRevoke: typeof URL.revokeObjectURL | undefined;
    let createObjectURL: ReturnType<typeof vi.fn>;
    let revokeObjectURL: ReturnType<typeof vi.fn>;
    let clicked: { download: string; href: string; inDocument: boolean }[];
    let click: ReturnType<typeof vi.spyOn>;

    beforeEach(() => {
      origCreate = URL.createObjectURL;
      origRevoke = URL.revokeObjectURL;
      createObjectURL = vi.fn(() => OBJECT_URL);
      revokeObjectURL = vi.fn();
      Object.defineProperty(URL, 'createObjectURL', { value: createObjectURL, configurable: true, writable: true });
      Object.defineProperty(URL, 'revokeObjectURL', { value: revokeObjectURL, configurable: true, writable: true });
      clicked = [];
      click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
        clicked.push({
          download: this.getAttribute('download') ?? '',
          href: this.getAttribute('href') ?? '',
          inDocument: document.contains(this),
        });
      });
    });

    afterEach(() => {
      Object.defineProperty(URL, 'createObjectURL', { value: origCreate, configurable: true, writable: true });
      Object.defineProperty(URL, 'revokeObjectURL', { value: origRevoke, configurable: true, writable: true });
    });

    it('saves a Blob of the given type through a temporary <a download>, without HTTP', async () => {
      const service = create();
      expect(service.native).toBe(false);

      await expect(service.saveContent(CSV_BYTES, FILENAME, MIME)).resolves.toBe('saved');

      expect(createObjectURL).toHaveBeenCalledTimes(1);
      const blob = createObjectURL.mock.calls[0][0] as Blob;
      expect(blob).toBeInstanceOf(Blob);
      expect(blob.type).toBe(MIME);
      expect(Array.from(new Uint8Array(await blob.arrayBuffer()))).toEqual(Array.from(CSV_BYTES));

      expect(click).toHaveBeenCalledTimes(1);
      expect(clicked[0].download).toBe(FILENAME);
      expect(clicked[0].href).toBe(OBJECT_URL);

      expect(document.querySelector(`a[href="${OBJECT_URL}"]`)).toBeNull();
      expect(document.querySelector('a[download]')).toBeNull();
      expect(revokeObjectURL).toHaveBeenCalledWith(OBJECT_URL);
      httpMock.expectNone(() => true);
    });

    it('keeps binary content intact', async () => {
      const service = create();
      await service.saveContent(BYTES_PADDED, 'x.bin', 'application/octet-stream');
      const blob = createObjectURL.mock.calls[0][0] as Blob;
      expect(blob.type).toBe('application/octet-stream');
      expect(Array.from(new Uint8Array(await blob.arrayBuffer()))).toEqual(Array.from(BYTES_PADDED));
    });
  });
});
