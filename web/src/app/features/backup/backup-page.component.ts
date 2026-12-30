import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  ElementRef,
  inject,
  Injector,
  OnInit,
  signal,
} from '@angular/core';
import { SessionService } from '../../core/session/session.service';
import { focusHeading } from '../../shared/focus-heading';
import { RecoverySheetCheckComponent } from '../recovery-sheet/recovery-sheet-check.component';
import { BackupSectionComponent } from './backup-section.component';
import { BackupStore } from './backup.store';
import { KeyRotationService } from './key-rotation.service';
import { KeysSectionComponent } from './keys-section.component';
import { RecoverySheetRenewalService } from './recovery-sheet-renewal.service';
import { RecoverySheetsSectionComponent } from './recovery-sheets-section.component';
import { GuideLinkComponent } from '../../shared/guide-link.component';

/**
 * `/backup` «Backup e chiavi» (US-08, US-11, US-32, US-34). Principal only. A
 * new recovery sheet takes the place of the sections until it is verified, so
 * that only the sheet is printed.
 */
@Component({
  selector: 'app-backup-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  providers: [BackupStore, KeyRotationService, RecoverySheetRenewalService],
  imports: [
    GuideLinkComponent,
    BackupSectionComponent,
    KeysSectionComponent,
    RecoverySheetsSectionComponent,
    RecoverySheetCheckComponent,
  ],
  template: `
    <h1>Backup e chiavi</h1>
    <app-guide-link guide="backup-e-recupero" />
    @if (renewal.sheet(); as sheet) {
      <p class="notice no-print">
        Il foglio precedente non vale più per il recupero. Stampa questo e verificalo prima di
        lasciare la pagina: Scrinium non lo salva.
      </p>
      <app-recovery-sheet-check
        [school]="school()"
        [label]="sheet.year.label"
        [kit]="sheet.kit"
        [verify]="verify"
        (verified)="onVerified()"
      />
    } @else {
      <div role="status">
        @if (message()) {
          <p class="success">{{ message() }}</p>
        }
      </div>
      @switch (store.state()) {
        @case ('loading') {
          <p role="status">Caricamento…</p>
        }
        @case ('error') {
          <p class="alert" role="alert">Non è stato possibile caricare la pagina.</p>
          <button class="btn btn-secondary" type="button" (click)="store.load()">Riprova</button>
        }
        @case ('ready') {
          <div class="sections">
            <app-backup-section />
            <app-keys-section />
            <app-recovery-sheets-section />
          </div>
        }
      }
    }
  `,
  styles: `
    .sections {
      display: grid;
      grid-template-columns: minmax(0, 1fr);
      gap: 1rem;
    }
  `,
})
export class BackupPageComponent implements OnInit {
  protected readonly store = inject(BackupStore);
  protected readonly renewal = inject(RecoverySheetRenewalService);
  private readonly session = inject(SessionService);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly injector = inject(Injector);

  protected readonly message = signal('');
  protected readonly school = computed(() => this.session.session()?.school ?? null);
  protected readonly verify = (code: string): Promise<void> => this.renewal.verify(code);

  constructor() {
    effect(() => {
      if (!this.renewal.sheet()) return;
      this.message.set('');
      focusHeading(this.host.nativeElement, this.injector);
    });
  }

  ngOnInit(): void {
    void this.store.load();
  }

  protected onVerified(): void {
    this.renewal.close();
    this.message.set(
      'Nuovo foglio verificato. Fai subito un backup, poi distruggi il foglio precedente: ' +
        "serve ancora per recuperare l'accesso dai backup già fatti.",
    );
    focusHeading(this.host.nativeElement, this.injector);
    void this.store.reload();
  }
}
