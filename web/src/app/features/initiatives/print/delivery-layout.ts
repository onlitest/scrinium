/**
 * Layout of the delivery slips (spec fetta-2 §5.7, docs/08-documenti-e-stampe.md):
 * one block of pages per class, instructions in the first slot of each block.
 * Pure functions.
 */

/** One slip: who receives it and what is printed on it. */
export interface DeliveryItem {
  /** `displayName(profile)`. */
  studentName: string;
  /** E.g. «3A», with track «3A · Liceo»; null without class. */
  className: string | null;
  /** Formatted pseudonym. */
  aiId: string;
  password: string | null;
}

/** The slips of one class, split into pages; the first slot is the instructions. */
export interface DeliveryBlock {
  className: string | null;
  /** Number of students (the instructions slot excluded). */
  count: number;
  pages: (DeliveryItem | 'instructions')[][];
}

const collator = new Intl.Collator('it', { sensitivity: 'base', numeric: true });

/** Italian collation; ties broken by plain comparison so the order is total. */
function compare(a: string, b: string): number {
  return collator.compare(a, b) || (a < b ? -1 : a > b ? 1 : 0);
}

/**
 * Groups the items by class (classes in Italian collation, students without a
 * class last), sorts each block by student name, puts the instructions in the
 * first slot and cuts the block into pages of `perPage` slots. Blocks never
 * share a page. The input is not modified.
 */
export function layoutDeliveryBlocks(items: DeliveryItem[], perPage: number): DeliveryBlock[] {
  const byClass = new Map<string | null, DeliveryItem[]>();
  for (const item of items) {
    const list = byClass.get(item.className) ?? [];
    list.push(item);
    byClass.set(item.className, list);
  }
  const classes = [...byClass.keys()].sort((a, b) =>
    a === null ? (b === null ? 0 : 1) : b === null ? -1 : compare(a, b),
  );
  return classes.map((className) => {
    const students = [...byClass.get(className)!].sort((a, b) =>
      compare(a.studentName, b.studentName),
    );
    const slots: (DeliveryItem | 'instructions')[] = ['instructions', ...students];
    const pages: (DeliveryItem | 'instructions')[][] = [];
    for (let i = 0; i < slots.length; i += perPage) pages.push(slots.slice(i, i + perPage));
    return { className, count: students.length, pages };
  });
}

/** Splits text into alternating runs of digits and non-digits (digits are printed in bold). */
export function markDigits(text: string): { text: string; digit: boolean }[] {
  return (text.match(/[0-9]+|[^0-9]+/g) ?? []).map((run) => ({
    text: run,
    digit: /^[0-9]/.test(run),
  }));
}
