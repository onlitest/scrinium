/** Texts of the cleanup with their singular (spec fetta-5 §8.2). */

function students(n: number): string {
  return n === 1 ? '1 studente' : `${n} studenti`;
}

export function willDelete(n: number, kept: number): string {
  const deleted =
    n === 1
      ? 'Verrà cancellato 1 studente che non partecipa a iniziative in corso.'
      : `Verranno cancellati ${n} studenti che non partecipano a iniziative in corso.`;
  return `${deleted} ${kept === 1 ? 'Ne resta' : 'Ne restano'} ${kept}.`;
}

export function enrolledWarning(n: number): string {
  return n === 1
    ? "1 di questi è iscritto a una classe dell'anno in corso: se deve ancora partecipare a " +
        "un'iniziativa, crea prima le sue credenziali."
    : `${n} di questi sono iscritti a una classe dell'anno in corso: se devono ancora partecipare ` +
        "a un'iniziativa, crea prima le loro credenziali.";
}

export function deleteStudents(n: number): string {
  return `Cancella ${students(n)}`;
}

export function studentsDeleted(n: number): string {
  return `${students(n)} ${n === 1 ? 'cancellato' : 'cancellati'}.`;
}
