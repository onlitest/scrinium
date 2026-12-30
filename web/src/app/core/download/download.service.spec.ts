// Spec: docs/specs/fetta-1.md §5 «Servizi con stato» (DownloadService).
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { DownloadService } from './download.service';

type GoWindow = Window & { go?: unknown };
const win = window as GoWindow;

const URL_ = '/assets/template.xlsx';
const FILENAME = 'Scrinium - modello studenti.xlsx';

// 0xfb 0xff 0xbf -> "+/+/", the trailing 0x00 forces "==" padding.
const BYTES_PADDED = new Uint8Array([0xfb, 0xff, 0xbf, 0x00]);
const BASE64_PADDED = '+/+/AA==';
// Single "=" padding, mixes '/' with letters.
const BYTES_ONE_PAD = new Uint8Array([0x3e, 0x3f, 0xff, 0x48, 0x69]);
const BASE64_ONE_PAD = 'Pj//SGk=';

/** Installs a Wails-like binding at window.go.main.Desktop.SaveFile. */
const setBinding = (saveFile: unknown) => {
  win.go = { main: { Desktop: { SaveFile: saveFile } } };
};

const toBuffer = (bytes: Uint8Array): ArrayBuffer =>
  bytes.buffer.slice(bytes.byteOffset, bytes.byteOffset + bytes.byteLength) as ArrayBuffer;

describe('DownloadService', () => {
  let httpMock: HttpTestingController;

  const create = (): DownloadService => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    httpMock = TestBed.inject(HttpTestingController);
    return TestBed.inject(DownloadService);
  };

  /** Waits for the GET of url (the service may issue it after a microtask) and checks it. */
  const expectGet = async (url = URL_) => {
    const req = await vi.waitFor(() => httpMock.expectOne(url));
    expect(req.request.method).toBe('GET');
    expect(req.request.responseType).toBe('arraybuffer');
    return req;
  };

  beforeEach(() => {
    delete win.go;
  });

  afterEach(() => {
    httpMock?.verify();
    delete win.go;
    vi.restoreAllMocks();
    document.querySelectorAll('a').forEach((a) => a.remove());
  });

  describe('native', () => {
    it('is false without window.go', () => {
      expect(create().native).toBe(false);
    });

    it('is false when window.go has no main.Desktop', () => {
      win.go = { main: {} };
      expect(create().native).toBe(false);
    });

    it('is false when SaveFile is not a function', () => {
      setBinding('nope');
      expect(create().native).toBe(false);
    });

    it('is true when SaveFile is a function', () => {
      setBinding(vi.fn());
      expect(create().native).toBe(true);
    });

    it('is read when the service is created', () => {
      const service = create();
      setBinding(vi.fn());
      expect(service.native).toBe(false);
    });
  });

  describe('save() with the native binding', () => {
    it('GETs the url as arraybuffer and passes filename and padded base64 to SaveFile', async () => {
      const saveFile = vi.fn(() => Promise.resolve(true));
      setBinding(saveFile);
      const service = create();

      const result = service.save(URL_, FILENAME);
      (await expectGet()).flush(toBuffer(BYTES_PADDED));

      await expect(result).resolves.toBe('saved');
      expect(saveFile).toHaveBeenCalledTimes(1);
      expect(saveFile).toHaveBeenCalledWith(FILENAME, BASE64_PADDED);
    });

    it('encodes with the standard alphabet and single "=" padding', async () => {
      const saveFile = vi.fn(() => Promise.resolve(true));
      setBinding(saveFile);
      const service = create();

      const result = service.save(URL_, FILENAME);
      (await expectGet()).flush(toBuffer(BYTES_ONE_PAD));

      await expect(result).resolves.toBe('saved');
      expect(saveFile).toHaveBeenCalledWith(FILENAME, BASE64_ONE_PAD);
    });

    it('resolves "cancelled" when SaveFile resolves false', async () => {
      const saveFile = vi.fn(() => Promise.resolve(false));
      setBinding(saveFile);
      const service = create();

      const result = service.save(URL_, FILENAME);
      (await expectGet()).flush(toBuffer(BYTES_PADDED));

      await expect(result).resolves.toBe('cancelled');
      expect(saveFile).toHaveBeenCalledTimes(1);
    });

    it('rejects when SaveFile rejects', async () => {
      const saveFile = vi.fn(() => Promise.reject(new Error('disk full')));
      setBinding(saveFile);
      const service = create();

      const result = service.save(URL_, FILENAME);
      (await expectGet()).flush(toBuffer(BYTES_PADDED));

      await expect(result).rejects.toBeTruthy();
    });

    it('rejects on a non-2xx response without calling SaveFile', async () => {
      const saveFile = vi.fn(() => Promise.resolve(true));
      setBinding(saveFile);
      const service = create();

      const result = service.save(URL_, FILENAME);
      (await expectGet()).flush(new ArrayBuffer(0), { status: 404, statusText: 'Not Found' });

      await expect(result).rejects.toBeTruthy();
      expect(saveFile).not.toHaveBeenCalled();
    });
  });

  describe('save() in a browser', () => {
    const OBJECT_URL = 'blob:http://localhost/0000-test';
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

    it('clicks a temporary <a download> with a blob: href, removes it, revokes the URL', async () => {
      const service = create();
      expect(service.native).toBe(false);

      const result = service.save(URL_, FILENAME);
      (await expectGet()).flush(toBuffer(BYTES_PADDED));

      await expect(result).resolves.toBe('saved');

      expect(createObjectURL).toHaveBeenCalledTimes(1);
      const blob = createObjectURL.mock.calls[0][0] as Blob;
      expect(blob).toBeInstanceOf(Blob);
      expect(blob.size).toBe(BYTES_PADDED.byteLength);
      expect(new Uint8Array(await blob.arrayBuffer())).toEqual(BYTES_PADDED);

      expect(click).toHaveBeenCalledTimes(1);
      expect(clicked).toHaveLength(1);
      expect(clicked[0].download).toBe(FILENAME);
      expect(clicked[0].href).toBe(OBJECT_URL);
      expect(clicked[0].href.startsWith('blob:')).toBe(true);

      expect(document.querySelector(`a[href="${OBJECT_URL}"]`)).toBeNull();
      expect(document.querySelector('a[download]')).toBeNull();

      expect(revokeObjectURL).toHaveBeenCalledWith(OBJECT_URL);
    });

    it('rejects on a non-2xx response without clicking anything', async () => {
      const service = create();

      const result = service.save(URL_, FILENAME);
      (await expectGet()).flush(new ArrayBuffer(0), { status: 500, statusText: 'Server Error' });

      await expect(result).rejects.toBeTruthy();
      expect(click).not.toHaveBeenCalled();
      expect(createObjectURL).not.toHaveBeenCalled();
    });
  });
});
