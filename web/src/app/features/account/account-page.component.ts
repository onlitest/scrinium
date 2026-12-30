import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { SessionService } from '../../core/session/session.service';
import { PasswordFormComponent } from './password-form.component';

/** `/account`: the user's own data and password (US-37). Every role, even without keys. */
@Component({
  selector: 'app-account-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [PasswordFormComponent],
  template: `
    <header class="page-head">
      <h1>Il tuo account</h1>
      @if (user(); as u) {
        <p class="sub">
          {{ u.last_name }} {{ u.first_name }} · {{ u.username }} ·
          {{ u.role === 'principal' ? 'Dirigente' : 'Docente' }}
        </p>
      }
    </header>
    <app-password-form />
  `,
})
export class AccountPageComponent {
  private readonly session = inject(SessionService);
  protected readonly user = computed(() => this.session.session()?.user ?? null);
}
