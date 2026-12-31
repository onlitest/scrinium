import { expect, type Locator, type Page } from '@playwright/test';

/**
 * Delivery slips (docs/specs/fetta-2.md §5.7 and §6 «Tagliando»): texts and
 * checks of the printed layout, through data-page, data-slot and data-panel.
 */

export const DEFAULT_INSTRUCTIONS = [
  'Accedi con le credenziali di questo tagliando.',
  'Non condividere la password e cambiala al primo accesso.',
  'Se qualcosa non funziona, avvisa il docente.',
];
/** For an initiative without initial passwords. */
export const DEFAULT_INSTRUCTIONS_NO_PASSWORD = [
  'Accedi con il nome utente di questo tagliando.',
  'Se qualcosa non funziona, avvisa il docente.',
];
export const AI_WARNING = [
  'Stai usando un sistema di intelligenza artificiale.',
  'Non inserire nomi, foto, dati sulla salute o sulla famiglia.',
];
const FOLDING_IMAGE = "Piega il tagliando a Z con il nome all'esterno e pinza i quattro angoli";
/** Compared in lowercase, in this order. */
const DELIVERY_STEPS = [
  "prima: responsabile dell'iniziativa",
  'taglia i tagliandi lungo le linee orizzontali',
  'piega a z sulla linea e sui segni, il nome resta fuori',
  'pinza i 4 angoli con i punti dritti e vicini ai bordi',
  'dai i tagliandi chiusi a chi li consegna',
  'in classe: chi consegna',
  'consegna il tagliando allo studente indicato',
  'chiedi allo studente di tagliare la matrice (la parte a sinistra, con i suoi dati)',
  'ritira la matrice e distruggila, il resto rimane allo studente',
  "assenti: restituisci il tagliando completo al responsabile dell'iniziativa",
];

export const sheets = (page: Page): Locator => page.locator('[data-page]');
export const slips = (page: Page): Locator => page.locator('[data-page] [data-slot="slip"]');
export const instructionSlots = (page: Page): Locator =>
  page.locator('[data-page] [data-slot="instructions"]');
export const panel = (slip: Locator, name: 'stub' | 'username' | 'access' | 'notes'): Locator =>
  slip.locator(`[data-panel="${name}"]`);

/** The username of a slip, without the line break of the longest ones. */
export async function slipUsername(slip: Locator): Promise<string> {
  const text = await slip.getByLabel('Nome utente', { exact: true }).innerText();
  return text.replace(/\s/g, '');
}

/** The instructions slot: class, number of slips, initiative, image and both groups of steps. */
export async function expectInstructionsSlot(
  slot: Locator,
  want: { heading: RegExp; count: number; initiative: string },
): Promise<void> {
  const inner = { useInnerText: true };
  await expect(slot).toContainText('Istruzioni per la consegna', inner);
  await expect(slot).toContainText(want.heading, inner);
  const count =
    want.count === 1 ? /(?<!\d)1 tagliando\b/ : new RegExp(`(?<!\\d)${want.count} tagliandi\\b`);
  await expect(slot).toContainText(count, inner);
  await expect(slot).toContainText(want.initiative);
  await expect(slot.getByRole('img', { name: FOLDING_IMAGE, exact: true })).toBeVisible();
  await expect(slot).toContainText('Piega a Z');
  await expect(slot).toContainText('Pinza i 4 angoli');

  const text = (await slot.innerText()).replace(/\s+/g, ' ').toLowerCase();
  let from = 0;
  for (const step of DELIVERY_STEPS) {
    const at = text.indexOf(step, from);
    expect(at, `«${step}», in order, in: ${text}`).toBeGreaterThanOrEqual(0);
    from = at + step.length;
  }
}

/** The fixed warning and the student instructions of a slip. */
export async function expectSlipTexts(slip: Locator, instructions: string[]): Promise<void> {
  for (const s of AI_WARNING) await expect(panel(slip, 'access')).toContainText(s);
  await expect(panel(slip, 'notes').getByRole('listitem')).toHaveText(instructions);
}

/** Lines taken by the text of an element. */
export async function lineCount(el: Locator): Promise<number> {
  return el.evaluate((root) => {
    const range = document.createRange();
    range.selectNodeContents(root);
    const rects = Array.from(range.getClientRects()).filter((r) => r.width > 0 && r.height > 0);
    const centres = rects.map((r) => (r.top + r.bottom) / 2).sort((a, b) => a - b);
    const gap = Math.min(...rects.map((r) => r.height)) / 2;
    return centres.filter((c, i) => i === 0 || c - centres[i - 1] > gap).length;
  });
}

/**
 * Runs `check` with the print styles and a viewport as wide as the printable
 * area of a portrait A4 sheet: 180 mm at 96 dpi.
 */
export async function withPrintLayout(page: Page, check: () => Promise<void>): Promise<void> {
  const viewport = page.viewportSize();
  await page.setViewportSize({ width: 680, height: 1010 });
  await page.emulateMedia({ media: 'print' });
  try {
    await check();
  } finally {
    // Not 'screen', which page.pdf() would then use too.
    await page.emulateMedia({ media: null });
    if (viewport) await page.setViewportSize(viewport);
  }
}

/** Every departure of the printed sheets from the layout of the spec, in words. */
async function layoutProblems(page: Page, initiative: string): Promise<string[]> {
  return page.evaluate((initiativeName) => {
    const MM = 96 / 25.4;
    const PX = 1; // rounding of the browser
    const PADDING = 6 * MM; // most a panel may be inset in its column
    const problems: string[] = [];
    const mm = (px: number) => `${(px / MM).toFixed(2)} mm`;
    interface Box {
      left: number;
      top: number;
      right: number;
      bottom: number;
    }
    const inside = (a: Box, b: Box) =>
      a.left >= b.left - PX &&
      a.right <= b.right + PX &&
      a.top >= b.top - PX &&
      a.bottom <= b.bottom + PX;
    const overlap = (a: Box, b: Box) =>
      Math.min(a.right, b.right) - Math.max(a.left, b.left) > PX &&
      Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top) > PX;

    /** Boxes of the visible lines of text; reports the text that is cut. */
    const textBoxes = (root: Element, slot: Element, where: string) => {
      const found: { text: string; box: Box }[] = [];
      const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
      for (let node = walker.nextNode(); node; node = walker.nextNode()) {
        const parent = node.parentElement;
        const text = (node.textContent ?? '').trim();
        if (!text || !parent?.checkVisibility({ visibilityProperty: true })) continue;

        // Ancestors that hide what overflows. Only the name of the initiative may be shortened.
        const clips: { box: Box; shortens: boolean }[] = [];
        let screenReaderOnly = false;
        for (let e: Element | null = parent; e; e = e === slot ? null : e.parentElement) {
          const style = getComputedStyle(e);
          if (style.overflowX === 'visible' && style.overflowY === 'visible') continue;
          const box = e.getBoundingClientRect();
          if (box.width <= PX || box.height <= PX) screenReaderOnly = true;
          const clamp = style.getPropertyValue('-webkit-line-clamp');
          const shortens =
            ((clamp !== '' && clamp !== 'none') || style.textOverflow === 'ellipsis') &&
            (e.textContent ?? '').includes(initiativeName);
          clips.push({ box, shortens });
        }
        if (screenReaderOnly) continue;

        const range = document.createRange();
        range.selectNodeContents(node);
        for (const r of Array.from(range.getClientRects())) {
          let box: Box = { left: r.left, top: r.top, right: r.right, bottom: r.bottom };
          for (const c of clips.filter((x) => x.shortens)) {
            box = {
              left: Math.max(box.left, c.box.left),
              top: Math.max(box.top, c.box.top),
              right: Math.min(box.right, c.box.right),
              bottom: Math.min(box.bottom, c.box.bottom),
            };
          }
          if (box.right - box.left <= PX || box.bottom - box.top <= PX) continue;
          if (clips.some((c) => !c.shortens && !inside(box, c.box))) {
            problems.push(`${where}: «${text}» is cut`);
          }
          found.push({ text, box });
        }
      }
      return found;
    };

    const pages = Array.from(document.querySelectorAll('[data-page]'));
    pages.forEach((sheet, p) => {
      const slots = Array.from(sheet.querySelectorAll('[data-slot]'));
      if (slots.length < 1 || slots.length > 5) {
        problems.push(`page ${p + 1}: ${slots.length} slots`);
      }
      slots.forEach((slot, s) => {
        const where = `page ${p + 1}, slot ${s + 1} (${slot.getAttribute('data-slot')})`;
        const box = slot.getBoundingClientRect();
        if (Math.abs(box.height - 49 * MM) > 0.5 * MM) {
          problems.push(`${where}: ${mm(box.height)} high`);
        }
        if (Math.abs(box.width - 180 * MM) > MM) problems.push(`${where}: ${mm(box.width)} wide`);
        const next = slots[s + 1]?.getBoundingClientRect();
        if (next && overlap(box, next)) problems.push(`${where}: overlaps the next slot`);

        const texts = textBoxes(slot, slot, where);
        if (texts.length === 0) problems.push(`${where}: no text`);
        for (const t of texts) {
          if (!inside(t.box, box)) problems.push(`${where}: «${t.text}» leaves the slot`);
        }
        if (slot.getAttribute('data-slot') !== 'slip') return;

        // Staples: no text within 4 mm of the top and bottom edges.
        for (const t of texts) {
          const top = t.box.top - box.top;
          const bottom = box.bottom - t.box.bottom;
          if (top < 4 * MM - PX) problems.push(`${where}: «${t.text}» ${mm(top)} from the top`);
          if (bottom < 4 * MM - PX) {
            problems.push(`${where}: «${t.text}» ${mm(bottom)} from the bottom`);
          }
        }

        const panels = new Map<string, { element: Element; box: Box }>();
        for (const name of ['stub', 'username', 'access', 'notes']) {
          const elements = slot.querySelectorAll(`[data-panel="${name}"]`);
          if (elements.length !== 1) {
            problems.push(`${where}: ${elements.length} panels «${name}»`);
            return;
          }
          panels.set(name, { element: elements[0], box: elements[0].getBoundingClientRect() });
        }

        // Long usernames shrink, but not below 8 pt.
        for (const e of panels
          .get('username')!
          .element.querySelectorAll('[aria-label="Nome utente"]')) {
          const pt = Number.parseFloat(getComputedStyle(e).fontSize) * 0.75;
          if (pt < 7.95) problems.push(`${where}: username at ${pt.toFixed(1)} pt`);
        }

        // Columns 1 : 1.25 : 1. An edge may be inset by the padding, never beyond its column.
        const fold1 = box.left + box.width / 3.25;
        const fold2 = box.left + (box.width * 2.25) / 3.25;
        const columns: [string, number, number][] = [
          ['stub', box.left, fold1],
          ['username', fold1, box.right],
          ['access', fold1, fold2],
          ['notes', fold2, box.right],
        ];
        for (const [name, left, right] of columns) {
          const b = panels.get(name)!.box;
          const insetLeft = b.left - left;
          const insetRight = right - b.right;
          if (insetLeft < -2 * PX || insetLeft > PADDING) {
            problems.push(`${where}: «${name}» starts ${mm(insetLeft)} from its column`);
          }
          if (insetRight < -2 * PX || insetRight > PADDING) {
            problems.push(`${where}: «${name}» ends ${mm(insetRight)} before its column`);
          }
        }

        for (const [name, own] of panels) {
          const ownTexts = textBoxes(own.element, slot, `${where}, «${name}»`);
          for (const [other, their] of panels) {
            if (other === name) continue;
            if (overlap(own.box, their.box)) {
              problems.push(`${where}: panels «${name}» and «${other}» overlap`);
            }
            for (const t of ownTexts) {
              if (overlap(t.box, their.box)) {
                problems.push(`${where}: «${t.text}» of «${name}» is over «${other}»`);
              }
            }
          }
        }
      });
    });
    return [...new Set(problems)];
  }, initiative);
}

/**
 * The layout of the open preview, as printed: measures of slots and columns,
 * text in its place, and a PDF with one portrait A4 page per sheet.
 */
export async function expectPrintedLayout(
  page: Page,
  want: { initiative: string; sheets: number; slips: number },
): Promise<void> {
  await expect(sheets(page)).toHaveCount(want.sheets);
  await expect(slips(page)).toHaveCount(want.slips);
  await expect(page.locator('[data-slot]')).toHaveCount(
    want.slips + (await instructionSlots(page).count()),
  );
  await withPrintLayout(page, async () => {
    expect(await layoutProblems(page, want.initiative)).toEqual([]);
  });

  // The page dictionaries of Chromium's PDFs are not compressed.
  const pdf = (await page.pdf({ preferCSSPageSize: true })).toString('latin1');
  expect(pdf.match(/\/Type\s*\/Page\b/g) ?? [], 'pages of the PDF').toHaveLength(want.sheets);
  const sizes = [...pdf.matchAll(/\/MediaBox\s*\[\s*0\s+0\s+([\d.]+)\s+([\d.]+)\s*\]/g)];
  expect(sizes.length).toBeGreaterThan(0);
  for (const [, width, height] of sizes) {
    expect(Math.abs(Number(width) - 595.28), `page width ${width} pt`).toBeLessThan(1.5);
    expect(Math.abs(Number(height) - 841.89), `page height ${height} pt`).toBeLessThan(1.5);
  }
}
