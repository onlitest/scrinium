import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { ComplianceApi } from '../../core/api';
import { RecordedPdfComponent } from '../../shared/recorded-pdf.component';

/** «Scheda tecnica» on `/anno` (US-40): one PDF for every initiative. */
@Component({
  selector: 'app-technical-sheet-section',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [RecordedPdfComponent],
  template: `
    <section class="card" aria-labelledby="ts-title">
      <h2 id="ts-title">Scheda tecnica</h2>
      <p>
        Un PDF che vale per tutte le iniziative: la checklist tecnica (§15.4), la bozza della
        dichiarazione del partner tecnologico della scuola (§13) e i limiti dichiarati. Allegalo al
        fascicolo di ogni iniziativa.
      </p>
      <app-recorded-pdf [create]="create" fallbackName="scheda-tecnica.pdf"
        >Scarica la scheda tecnica</app-recorded-pdf
      >
    </section>
  `,
})
export class TechnicalSheetSectionComponent {
  private readonly api = inject(ComplianceApi);
  protected readonly create = () => this.api.createTechnicalSheet();
}
