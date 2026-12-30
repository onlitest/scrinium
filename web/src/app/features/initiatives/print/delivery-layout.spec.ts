// Spec: docs/specs/fetta-2.md §5.7 (delivery sheets) and §6 «Tagliando».
// Assumed module: `./delivery-layout`. Synthetic names only.
import { type DeliveryBlock, type DeliveryItem, layoutDeliveryBlocks, markDigits } from './delivery-layout';

const item = (studentName: string, className: string | null, n = 1): DeliveryItem => ({
  studentName,
  className,
  aiId: `00000-00000-00000-00000-00000${n % 10}`,
  password: null,
});

const students = (block: DeliveryBlock) =>
  block.pages.flat().filter((s): s is DeliveryItem => s !== 'instructions');
const names = (block: DeliveryBlock) => students(block).map((s) => s.studentName);

describe('layoutDeliveryBlocks', () => {
  it('returns no blocks for no items', () => {
    expect(layoutDeliveryBlocks([], 4)).toEqual([]);
  });

  it('makes one block per class with its count', () => {
    const blocks = layoutDeliveryBlocks(
      [item('Bianchi Anna', '2B'), item('Rossi Luca', '1A'), item('Verdi Carla', '2B'), item('Neri Paolo', '1A'), item('Gialli Sara', '2B')],
      4,
    );
    expect(blocks.map((b) => b.className)).toEqual(['1A', '2B']);
    expect(blocks.map((b) => b.count)).toEqual([2, 3]);
  });

  it('orders blocks by class name (Italian collation), students without class last', () => {
    const blocks = layoutDeliveryBlocks(
      [
        item('Uno Alfa', null),
        item('Due Beta', '3B'),
        item('Tre Gamma', '1A'),
        item('Quattro Delta', '3A · Liceo'),
        item('Cinque Epsilon', '3A'),
        item('Sei Zeta', '2C'),
      ],
      4,
    );
    expect(blocks.map((b) => b.className)).toEqual(['1A', '2C', '3A', '3A · Liceo', '3B', null]);
  });

  it('class names compare case-insensitively like Italian collation', () => {
    const blocks = layoutDeliveryBlocks([item('A A', '1b'), item('B B', '1A'), item('C C', '1C')], 4);
    expect(blocks.map((b) => b.className)).toEqual(['1A', '1b', '1C']);
  });

  it('orders students inside a block by name with Italian collation (accents, case)', () => {
    const [block] = layoutDeliveryBlocks(
      [
        item('Zanetti Marco', '1A'),
        item('Esposito Giulia', '1A'),
        item('Èrcoli Davide', '1A'),
        item('de Luca Elena', '1A'),
        item('De Santis Franco', '1A'),
        item('Abate Ottavio', '1A'),
      ],
      10,
    );
    expect(names(block)).toEqual([
      'Abate Ottavio',
      'de Luca Elena',
      'De Santis Franco',
      'Èrcoli Davide',
      'Esposito Giulia',
      'Zanetti Marco',
    ]);
  });

  it('puts the instructions in the first slot of every block', () => {
    const blocks = layoutDeliveryBlocks(
      [item('Rossi Luca', '1A'), item('Bianchi Anna', '2B'), item('Verdi Carla', null)],
      4,
    );
    expect(blocks).toHaveLength(3);
    for (const b of blocks) {
      expect(b.pages[0][0]).toBe('instructions');
      expect(b.pages.flat().filter((s) => s === 'instructions')).toHaveLength(1);
    }
  });

  it('splits a block into pages of perPage slots (instructions count as a slot)', () => {
    const items = ['Alfa', 'Beta', 'Gamma', 'Delta', 'Epsilon'].map((n, i) => item(`${n} Test`, '1A', i));
    const [block] = layoutDeliveryBlocks(items, 4);
    expect(block.count).toBe(5);
    expect(block.pages.map((p) => p.length)).toEqual([4, 2]);
    expect(block.pages[0]).toEqual(['instructions', items[0], items[1], items[3]]); // Alfa, Beta, Delta
    expect(block.pages[1]).toEqual([items[4], items[2]]); // Epsilon, Gamma
  });

  it('fills pages exactly when the slots are a multiple of perPage', () => {
    const items = ['A', 'B', 'C', 'D', 'E', 'F', 'G'].map((n) => item(`${n} Test`, '1A'));
    const [block] = layoutDeliveryBlocks(items, 4);
    expect(block.pages.map((p) => p.length)).toEqual([4, 4]);
  });

  it('with perPage 1 the instructions have a page of their own', () => {
    const [block] = layoutDeliveryBlocks([item('A Test', '1A'), item('B Test', '1A')], 1);
    expect(block.pages).toEqual([['instructions'], [item('A Test', '1A')], [item('B Test', '1A')]]);
  });

  it('never mixes classes on a page and keeps every item exactly once', () => {
    const classes = ['1A', '1B', '2A', null];
    const items: DeliveryItem[] = [];
    for (let i = 0; i < 37; i++) items.push(item(`Studente ${String(i).padStart(2, '0')}`, classes[i % 4], i));
    const blocks = layoutDeliveryBlocks(items, 4);

    expect(blocks.map((b) => b.className)).toEqual(['1A', '1B', '2A', null]);
    let total = 0;
    for (const b of blocks) {
      expect(b.count).toBe(students(b).length);
      total += b.count;
      for (const page of b.pages) {
        expect(page.length).toBeGreaterThan(0);
        expect(page.length).toBeLessThanOrEqual(4);
        for (const s of page) if (s !== 'instructions') expect(s.className).toBe(b.className);
      }
      // Every page but the last is full.
      for (const page of b.pages.slice(0, -1)) expect(page).toHaveLength(4);
      expect(b.pages).toHaveLength(Math.ceil((b.count + 1) / 4));
    }
    expect(total).toBe(37);
    expect(blocks.flatMap(students)).toHaveLength(37);
    expect(new Set(blocks.flatMap(students))).toEqual(new Set(items));
  });

  it('keeps aiId and password of each item', () => {
    const it1: DeliveryItem = { studentName: 'Rossi Luca', className: '1A', aiId: 'lab-0a1b', password: 'Ab3dEf7hJm9n' };
    const [block] = layoutDeliveryBlocks([it1], 4);
    expect(block.pages).toEqual([['instructions', it1]]);
  });

  it('does not modify the input array', () => {
    const items = [item('Zeta Test', '2A'), item('Alfa Test', '1A')];
    const copy = [...items];
    layoutDeliveryBlocks(items, 4);
    expect(items).toEqual(copy);
  });
});

describe('markDigits', () => {
  it('splits into runs of digits and non-digits', () => {
    expect(markDigits('ab12cD3')).toEqual([
      { text: 'ab', digit: false },
      { text: '12', digit: true },
      { text: 'cD', digit: false },
      { text: '3', digit: true },
    ]);
  });

  it('handles a pseudonym with separators', () => {
    expect(markDigits('6YNPZ-EY001')).toEqual([
      { text: '6', digit: true },
      { text: 'YNPZ-EY', digit: false },
      { text: '001', digit: true },
    ]);
  });

  it('all digits or no digits give one run', () => {
    expect(markDigits('2345')).toEqual([{ text: '2345', digit: true }]);
    expect(markDigits('abc-DEF')).toEqual([{ text: 'abc-DEF', digit: false }]);
  });

  it('joined back gives the text, with alternating runs', () => {
    for (const s of ['deadbeef-0001-0203-fedc-ba9876543210', 'Ab3dEf7hJm9n', 'lab.3-00041-06105']) {
      const runs = markDigits(s);
      expect(runs.map((r) => r.text).join('')).toBe(s);
      for (const r of runs) {
        expect(r.text.length).toBeGreaterThan(0);
        expect(/^[0-9]+$/.test(r.text)).toBe(r.digit);
        if (!r.digit) expect(r.text).not.toMatch(/[0-9]/);
      }
      for (let i = 1; i < runs.length; i++) expect(runs[i].digit).not.toBe(runs[i - 1].digit);
    }
  });

  it('returns no runs for an empty string', () => {
    expect(markDigits('')).toEqual([]);
  });
});
