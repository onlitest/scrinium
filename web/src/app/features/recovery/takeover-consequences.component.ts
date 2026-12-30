import { ChangeDetectionStrategy, Component, input } from '@angular/core';

/**
 * What a takeover does to the account of the replaced principal (US-34): shown
 * when choosing it and again right above the final confirmation.
 */
@Component({
  selector: 'app-takeover-consequences',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section aria-labelledby="takeover-title">
      <h2 id="takeover-title">Che cosa succede all'account di {{ name() }}</h2>
      <ul>
        <li><strong>Viene revocato subito, appena completi il subentro.</strong></li>
        <li>Non potrà più entrare e perde tutte le chiavi.</li>
        <li>Non si può annullare: per farlo rientrare servirà un nuovo invito.</li>
        <li>Il registro conserva le operazioni di entrambi, ciascuna con il suo nome.</li>
        <li>Studenti, iniziative, credenziali e docenti abilitati restano come sono.</li>
      </ul>
    </section>
  `,
  styles: `
    section {
      margin: 1.5rem 0;
      padding: 1rem 1.25rem;
      border: 1px solid var(--danger);
      border-radius: var(--radius);
      background: var(--surface);
    }
    h2 {
      margin: 0 0 0.5rem;
      font-size: 1.125rem;
      color: var(--danger);
    }
    ul {
      margin: 0;
      padding-left: 1.25rem;
    }
    li + li {
      margin-top: 0.35rem;
    }
  `,
})
export class TakeoverConsequencesComponent {
  /** «Cognome Nome» of the principal who will be revoked. */
  readonly name = input.required<string>();
}
