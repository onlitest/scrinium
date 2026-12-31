import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  OnInit,
  signal,
} from '@angular/core';
import { firstValueFrom } from 'rxjs';
import {
  AuthorizationData,
  InitiativesApi,
  SchoolApi,
  SchoolProfileUpdate,
} from '../../../core/api';
import { PdfDownloadComponent } from '../../../shared/pdf-download.component';
import { accessError } from '../../teachers/access-errors';

/** Limits of the API. */
const SCHOOL_TEXT_MAX = 1000;
const INITIATIVE_TEXT_MAX = 2000;

/**
 * «Verbale di autorizzazione» of an initiative (US-17), principal only: the PDF
 * and its optional texts, some shared by the whole school and some of the
 * initiative. The PDF is made from the saved data, so it waits for a save.
 */
@Component({
  selector: 'app-authorization-section',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [PdfDownloadComponent],
  template: `
    <section aria-labelledby="ar-title">
      <h2 id="ar-title">Verbale di autorizzazione</h2>
      @if (state() === 'loading') {
        <p role="status">Caricamento…</p>
      }
      @if (school(); as s) {
        @if (initiative(); as i) {
          <form (submit)="save($event)" novalidate>
            <p>I campi sono facoltativi: quelli vuoti restano in bianco, da compilare a mano.</p>
            <fieldset aria-describedby="ad-school-hint">
              <legend>Per tutta la scuola</legend>
              <p id="ad-school-hint">Valgono per tutte le iniziative.</p>
              <div class="field">
                <label for="ad-dpo">RPD/DPO: nome e contatti</label>
                <textarea
                  id="ad-dpo"
                  rows="2"
                  [attr.maxlength]="schoolMax"
                  [value]="s.dpo"
                  (input)="setSchool({ dpo: $any($event.target).value })"
                ></textarea>
              </div>
              <div class="field">
                <label for="ad-info">Come informate docenti e studenti</label>
                <textarea
                  id="ad-info"
                  rows="3"
                  [attr.maxlength]="schoolMax"
                  [value]="s.training_info"
                  (input)="setSchool({ training_info: $any($event.target).value })"
                ></textarea>
              </div>
            </fieldset>
            <fieldset>
              <legend>Per questa iniziativa</legend>
              <div class="field">
                <label for="ad-training">Informativa e formazione: date e note</label>
                <textarea
                  id="ad-training"
                  rows="3"
                  [attr.maxlength]="initiativeMax"
                  [value]="i.training_notes"
                  (input)="setInitiative({ training_notes: $any($event.target).value })"
                ></textarea>
              </div>
              <div class="field">
                <label for="ad-opinion">Parere dell'RPD/DPO o DPIA</label>
                <textarea
                  id="ad-opinion"
                  rows="3"
                  [attr.maxlength]="initiativeMax"
                  [value]="i.dpo_opinion"
                  (input)="setInitiative({ dpo_opinion: $any($event.target).value })"
                ></textarea>
              </div>
              <div class="field">
                <label for="ad-review">Data di riesame</label>
                <input
                  id="ad-review"
                  type="date"
                  [value]="i.review_on ?? ''"
                  (input)="setInitiative({ review_on: $any($event.target).value || null })"
                />
              </div>
            </fieldset>
            @if (error()) {
              <p class="alert" role="alert">{{ error() }}</p>
            }
            <div role="status">
              @if (saved()) {
                <p class="success">Dati salvati.</p>
              }
            </div>
            <div class="actions">
              <button class="btn" type="submit" [disabled]="busy() || !changed()">Salva</button>
              <app-pdf-download
                fallbackName="verbale-autorizzazione.pdf"
                [url]="initiativesApi.authorizationReportUrl(initiativeId())"
                [disabled]="busy() || changed()"
                [describedBy]="changed() ? 'ad-unsaved' : ''"
                >Scarica il verbale</app-pdf-download
              >
            </div>
            @if (changed()) {
              <p id="ad-unsaved">Salva le modifiche per scaricare il verbale aggiornato.</p>
            }
          </form>
        }
      }
      @if (state() === 'error') {
        <p class="alert" role="alert">Non è stato possibile caricare i dati.</p>
        <button class="btn btn-secondary" type="button" (click)="load()">Riprova</button>
      }
    </section>
  `,
  styles: `
    section {
      margin-top: 1.5rem;
    }
    form {
      max-width: 44rem;
    }
    fieldset {
      min-width: 0;
      margin: 0 0 1rem;
      padding: 0.5rem 1rem 0;
      border: 1px solid var(--line);
      border-radius: var(--radius);
    }
    fieldset p {
      margin: 0 0 0.75rem;
      font-size: 0.875rem;
      color: var(--ink-soft);
    }
    legend {
      padding: 0 0.4rem;
      font-weight: 700;
    }
  `,
})
export class AuthorizationSectionComponent implements OnInit {
  readonly initiativeId = input.required<string>();

  protected readonly initiativesApi = inject(InitiativesApi);
  private readonly schoolApi = inject(SchoolApi);
  protected readonly schoolMax = SCHOOL_TEXT_MAX;
  protected readonly initiativeMax = INITIATIVE_TEXT_MAX;

  protected readonly state = signal<'loading' | 'ready' | 'error'>('loading');
  protected readonly school = signal<SchoolProfileUpdate | null>(null);
  protected readonly initiative = signal<AuthorizationData | null>(null);
  /** As on the server. Only what differs is sent: each save is recorded in the audit log. */
  private readonly savedSchool = signal<SchoolProfileUpdate | null>(null);
  private readonly savedInitiative = signal<AuthorizationData | null>(null);
  private readonly schoolChanged = computed(() => {
    const [now, before] = [this.school(), this.savedSchool()];
    return now?.dpo !== before?.dpo || now?.training_info !== before?.training_info;
  });
  private readonly initiativeChanged = computed(() => {
    const [now, before] = [this.initiative(), this.savedInitiative()];
    return (
      now?.training_notes !== before?.training_notes ||
      now?.dpo_opinion !== before?.dpo_opinion ||
      now?.review_on !== before?.review_on
    );
  });
  protected readonly changed = computed(() => this.schoolChanged() || this.initiativeChanged());
  protected readonly saved = signal(false);
  protected readonly busy = signal(false);
  protected readonly error = signal('');

  ngOnInit(): void {
    void this.load();
  }

  protected async load(): Promise<void> {
    this.state.set('loading');
    try {
      const [{ dpo, training_info }, initiative] = await Promise.all([
        firstValueFrom(this.schoolApi.get()),
        firstValueFrom(this.initiativesApi.authorization(this.initiativeId())),
      ]);
      this.school.set({ dpo, training_info });
      this.savedSchool.set({ dpo, training_info });
      this.initiative.set(initiative);
      this.savedInitiative.set(initiative);
      this.state.set('ready');
    } catch {
      this.state.set('error');
    }
  }

  protected setSchool(change: Partial<SchoolProfileUpdate>): void {
    this.school.update((school) => school && { ...school, ...change });
    this.saved.set(false);
  }

  protected setInitiative(change: Partial<AuthorizationData>): void {
    this.initiative.update((initiative) => initiative && { ...initiative, ...change });
    this.saved.set(false);
  }

  protected async save(event: Event): Promise<void> {
    event.preventDefault();
    const school = this.school();
    const initiative = this.initiative();
    if (!school || !initiative || this.busy() || !this.changed()) return;
    this.busy.set(true);
    this.error.set('');
    try {
      if (this.schoolChanged()) {
        await firstValueFrom(
          this.schoolApi.update({
            dpo: school.dpo.trim(),
            training_info: school.training_info.trim(),
          }),
        );
        this.savedSchool.set(school);
      }
      if (this.initiativeChanged()) {
        await firstValueFrom(
          this.initiativesApi.updateAuthorization(this.initiativeId(), {
            training_notes: initiative.training_notes.trim(),
            dpo_opinion: initiative.dpo_opinion.trim(),
            review_on: initiative.review_on,
          }),
        );
        this.savedInitiative.set(initiative);
      }
      this.saved.set(true);
    } catch (error) {
      this.error.set(accessError(error) ?? '');
    } finally {
      this.busy.set(false);
    }
  }
}
