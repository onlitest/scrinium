/** Day «GG/MM/AAAA» and time «HH:MM» of an RFC 3339 instant in the Europe/Rome time zone. */
function romeParts(instant: string): { day: string; time: string } {
  const date = new Date(instant);
  const timeZone = 'Europe/Rome';
  const day = new Intl.DateTimeFormat('it-IT', {
    timeZone,
    day: '2-digit',
    month: '2-digit',
    year: 'numeric',
  }).format(date);
  const time = new Intl.DateTimeFormat('it-IT', {
    timeZone,
    hour: '2-digit',
    minute: '2-digit',
  }).format(date);
  return { day, time };
}

/** RFC 3339 instant → «GG/MM/AAAA alle HH:MM» in the Europe/Rome time zone. */
export function itDateTime(instant: string): string {
  const { day, time } = romeParts(instant);
  return `${day} alle ${time}`;
}

/** RFC 3339 instant → «GG/MM/AAAA, HH:MM» in the Europe/Rome time zone. */
export function itDateCommaTime(instant: string): string {
  const { day, time } = romeParts(instant);
  return `${day}, ${time}`;
}

/** `YYYY-MM-DD` → `GG/MM/AAAA`; other text is returned unchanged. */
export function itDate(iso: string): string {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(iso);
  return m ? `${m[3]}/${m[2]}/${m[1]}` : iso;
}

/** Today in the Europe/Rome time zone, as `YYYY-MM-DD` (the server's «oggi»). */
export function todayRome(now: Date = new Date()): string {
  return new Intl.DateTimeFormat('en-CA', {
    timeZone: 'Europe/Rome',
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  }).format(now);
}

/** True for a real calendar date written as `YYYY-MM-DD`. */
export function isIsoDate(text: string): boolean {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(text);
  if (!m) return false;
  const d = new Date(Date.UTC(Number(m[1]), Number(m[2]) - 1, Number(m[3])));
  return d.toISOString().slice(0, 10) === text;
}

/** An ISO date moved by a number of days. */
export function addDays(iso: string, days: number): string {
  const date = new Date(`${iso}T00:00:00Z`);
  date.setUTCDate(date.getUTCDate() + days);
  return date.toISOString().slice(0, 10);
}
