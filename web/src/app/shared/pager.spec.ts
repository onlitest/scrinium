import { signal } from '@angular/core';
import { PAGE_SIZE, createPager, type Pager } from './pager';

// Contract: docs/specs/fetta-1.md §6 «Elenchi a pagine».

const items = (n: number) => Array.from({ length: n }, (_, i) => i + 1);

/** Everything the paginator shows, plus the first and last row. */
const view = (p: Pager<number>) => ({
  page: p.page(),
  pageCount: p.pageCount(),
  from: p.from(),
  to: p.to(),
  total: p.total(),
  rows: [p.rows().length, p.rows().at(0), p.rows().at(-1)],
});

describe('createPager', () => {
  it('has 50 rows per page', () => {
    expect(PAGE_SIZE).toBe(50);
  });

  it('has one empty page without rows', () => {
    const p = createPager(signal<number[]>([]));
    expect(p.rows()).toEqual([]);
    expect(view(p)).toMatchObject({ page: 1, pageCount: 1, from: 0, to: 0, total: 0 });
  });

  it('keeps exactly 50 rows on one page', () => {
    const p = createPager(signal(items(50)));
    expect(view(p)).toEqual({
      page: 1,
      pageCount: 1,
      from: 1,
      to: 50,
      total: 50,
      rows: [50, 1, 50],
    });
  });

  it('puts row 51 on a second page', () => {
    const p = createPager(signal(items(51)));
    expect(view(p)).toEqual({
      page: 1,
      pageCount: 2,
      from: 1,
      to: 50,
      total: 51,
      rows: [50, 1, 50],
    });
    p.goTo(2);
    expect(view(p)).toEqual({
      page: 2,
      pageCount: 2,
      from: 51,
      to: 51,
      total: 51,
      rows: [1, 51, 51],
    });
  });

  it('shows a full middle page and a partial last page', () => {
    const p = createPager(signal(items(312)));
    p.goTo(2);
    expect(view(p)).toMatchObject({
      page: 2,
      pageCount: 7,
      from: 51,
      to: 100,
      rows: [50, 51, 100],
    });
    p.goTo(7);
    expect(view(p)).toMatchObject({ page: 7, from: 301, to: 312, rows: [12, 301, 312] });
  });

  it('clamps goTo to 1..pageCount', () => {
    const p = createPager(signal(items(120)));
    for (const [asked, expected] of [
      [99, 3],
      [0, 1],
      [4, 3],
      [-5, 1],
    ]) {
      p.goTo(asked);
      expect(p.page(), `goTo(${asked})`).toBe(expected);
    }
    // No leftover from the attempts beyond the end: one step back is page 2.
    p.goTo(99);
    p.goTo(p.page() - 1);
    expect(p.page()).toBe(2);
  });

  it('goes to the last page when the source shrinks', () => {
    const source = signal(items(120));
    const p = createPager(source);
    p.goTo(3);
    source.set(items(60));
    expect(view(p)).toEqual({
      page: 2,
      pageCount: 2,
      from: 51,
      to: 60,
      total: 60,
      rows: [10, 51, 60],
    });
    source.set([]);
    expect(view(p)).toMatchObject({ page: 1, pageCount: 1, from: 0, to: 0, total: 0 });
  });

  it('keeps the page when the source grows', () => {
    const source = signal(items(60));
    const p = createPager(source);
    p.goTo(2);
    source.set(items(130));
    expect(view(p)).toEqual({
      page: 2,
      pageCount: 3,
      from: 51,
      to: 100,
      total: 130,
      rows: [50, 51, 100],
    });
  });

  it('keeps the position in the signal it is given', () => {
    const page = signal(2);
    const source = signal(items(120));
    const p = createPager(source, page);
    expect(view(p)).toMatchObject({ page: 2, from: 51 });

    p.goTo(3);
    expect(page()).toBe(3);
    // A new pager on the same signal starts where the first one was.
    expect(createPager(source, page).page()).toBe(3);

    page.set(1);
    expect(view(p)).toMatchObject({ page: 1, from: 1 });
    page.set(99);
    expect(view(p)).toMatchObject({ page: 3, from: 101, to: 120 });
  });
});
