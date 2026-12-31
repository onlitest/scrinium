import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { firstValueFrom } from 'rxjs';
import { ComplianceApi, SchoolManagement, SchoolManagementApi } from '../../core/api';
import { RecordedPdfComponent } from '../../shared/recorded-pdf.component';
import { ManagementFormComponent } from './management/management-form.component';

/**
 * «Scheda tecnica» on `/anno` (US-40): one PDF for every initiative, once the
 * principal has said who manages Scrinium.
 */
@Component({
  selector: 'app-technical-sheet-section',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ManagementFormComponent, RecordedPdfComponent],
  template: `
    <section class="card" aria-labelledby="ts-title">
      <h2 id="ts-title">Scheda tecnica</h2>
      <p>
        Un PDF che vale per tutte le iniziative: la checklist tecnica (§15.4), la dichiarazione da
        firmare (§13) e i limiti dichiarati. Allegalo al fascicolo di ogni iniziativa.
      </p>
      @if (management(); as m) {
        <app-management-form
          [saved]="m"
          (savedChange)="management.set($event)"
          (dirty)="changed.set($event)"
        />
        @let blocked = changed() || !m.managed_by;
        <app-recorded-pdf
          [create]="create"
          fallbackName="scheda-tecnica.pdf"
          [disabled]="blocked"
          [describedBy]="blocked ? 'ts-unsaved' : ''"
          >Scarica la scheda tecnica</app-recorded-pdf
        >
        @if (blocked) {
          <p id="ts-unsaved">Salva chi gestisce Scrinium per scaricare la scheda.</p>
        }
      } @else if (failed()) {
        <p class="alert" role="alert">Non è stato possibile caricare i dati.</p>
        <button class="btn btn-secondary" type="button" (click)="load()">Riprova</button>
      } @else {
        <p role="status">Caricamento…</p>
      }
    </section>
  `,
})
export class TechnicalSheetSectionComponent implements OnInit {
  private readonly api = inject(ComplianceApi);
  private readonly managementApi = inject(SchoolManagementApi);

  protected readonly management = signal<SchoolManagement | null>(null);
  protected readonly changed = signal(false);
  protected readonly failed = signal(false);
  protected readonly create = () => this.api.createTechnicalSheet();

  ngOnInit(): void {
    void this.load();
  }

  protected async load(): Promise<void> {
    this.failed.set(false);
    try {
      this.management.set(await firstValueFrom(this.managementApi.get()));
    } catch {
      this.failed.set(true);
    }
  }
}
