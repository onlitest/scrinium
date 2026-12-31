import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Updates } from '../../core/api';
import { DOWNLOAD_URL, RELEASES_URL } from '../../core/links';
import { itDate } from '../../shared/date-time';
import { ExternalLinkDirective } from '../../shared/external-link.directive';
import { ModalDialogComponent } from '../../shared/modal-dialog.component';
import { noticeTitle } from './update-labels';

/** The new versions and the notices about the one in use (US-43). */
@Component({
  selector: 'app-update-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [ExternalLinkDirective, ModalDialogComponent, RouterLink],
  template: `
    <app-modal-dialog [heading]="heading()" (dismissed)="closed.emit()">
      @for (notice of updates().notices; track notice.id) {
        <div [class]="notice.severity === 'critical' ? 'alert' : 'notice'">
          <p>
            <strong>{{ title(notice) }}</strong>
          </p>
          <p>{{ notice.text }}</p>
        </div>
      }
      @if (updates().outdated) {
        <p>Stai usando la versione {{ updates().current }}. Prima di aggiornare fai un backup.</p>
        <h3 id="update-changes">Che cosa cambia</h3>
        <div class="changes" role="region" aria-labelledby="update-changes" tabindex="0">
          @for (v of updates().versions; track v.version) {
            <h4>Versione {{ v.version }} del {{ date(v.date) }}</h4>
            @for (group of v.changes; track $index) {
              @if (group.title) {
                <p class="group">{{ group.title }}</p>
              }
              <ul>
                @for (item of group.items; track $index) {
                  <li>{{ item }}</li>
                }
              </ul>
            }
          }
        </div>
      }
      <ul class="links">
        @if (updates().outdated) {
          <li><a appExternalLink [href]="download">Scarica la nuova versione</a></li>
        }
        <li><a appExternalLink [href]="releases">Tutte le versioni</a></li>
        <li>
          <a routerLink="/informazioni" fragment="aggiornamenti" (click)="closed.emit()"
            >Impostazioni di questo avviso</a
          >
        </li>
      </ul>
      <div class="actions">
        <span class="spacer"></span>
        <button class="btn" type="button" (click)="closed.emit()">Chiudi</button>
      </div>
    </app-modal-dialog>
  `,
  styles: `
    .alert,
    .notice {
      margin-bottom: 1rem;
      overflow-wrap: anywhere;
    }
    .alert p,
    .notice p {
      margin: 0;
      font-weight: 400;
      white-space: pre-line;
    }
    h3 {
      margin: 1rem 0 0.5rem;
      font-size: 1.125rem;
    }
    .changes {
      max-height: 40vh;
      overflow: auto;
      padding: 0.75rem 1rem;
      border: 1px solid var(--line);
      border-radius: var(--radius);
      overflow-wrap: anywhere;
    }
    h4 {
      margin: 0 0 0.5rem;
      font-size: 1rem;
    }
    ul + h4 {
      margin-top: 1.25rem;
    }
    .group {
      margin: 0.5rem 0 0.25rem;
      font-weight: 600;
    }
    .changes ul {
      margin: 0;
      padding-left: 1.25rem;
    }
    .links {
      margin: 1rem 0 0;
      padding: 0;
      list-style: none;
    }
  `,
})
export class UpdateDialogComponent {
  readonly updates = input.required<Updates>();
  readonly closed = output<void>();

  protected readonly download = DOWNLOAD_URL;
  protected readonly releases = RELEASES_URL;
  protected readonly date = itDate;
  protected readonly title = noticeTitle;
  protected readonly heading = computed(() => {
    const [latest] = this.updates().versions;
    return latest ? `È disponibile Scrinium ${latest.version}` : 'Avviso sulla versione in uso';
  });
}
