/**
 * Rules for school-year labels (spec §3.5): `AAAA/AAAA`, the second year
 * equal to the first plus one.
 */

/**
 * Label of the current school year: from September the year that starts,
 * before September the one that started the previous autumn.
 */
export function currentSchoolYearLabel(now: Date = new Date()): string {
  const year = now.getFullYear();
  const first = now.getMonth() >= 8 ? year : year - 1;
  return `${first}/${first + 1}`;
}

/** True if `label` is `AAAA/AAAA` with consecutive years. */
export function isValidSchoolYearLabel(label: string): boolean {
  const match = /^(\d{4})\/(\d{4})$/.exec(label.trim());
  return !!match && Number(match[2]) === Number(match[1]) + 1;
}

/**
 * The year to propose when one is opened: the current one or, if it `exists`
 * already, the first that does not.
 */
export function nextSchoolYearLabel(exists: string[], now: Date = new Date()): string {
  let label = currentSchoolYearLabel(now);
  while (exists.includes(label)) {
    const second = Number(label.slice(5));
    label = `${second}/${second + 1}`;
  }
  return label;
}
