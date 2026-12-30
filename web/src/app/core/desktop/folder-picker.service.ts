import { Injectable } from '@angular/core';

/** Native folder dialog: resolves the path, or "" when the user cancels it. */
type ChooseFolderBinding = () => Promise<string>;

type WailsWindow = Window & { go?: { main?: { Desktop?: { ChooseFolder?: unknown } } } };

/**
 * Chooses a folder of the computer with the native dialog of the desktop app
 * (`window.go.main.Desktop.ChooseFolder`). A browser cannot give the path of a
 * folder, so there {@link available} is false and the choice is not offered.
 */
@Injectable({ providedIn: 'root' })
export class FolderPickerService {
  private readonly chooseFolder = FolderPickerService.binding();

  /** True in the desktop app. */
  readonly available = this.chooseFolder !== null;

  /** The absolute path chosen by the user, or null when cancelled. */
  async choose(): Promise<string | null> {
    if (!this.chooseFolder) throw new Error('No native folder dialog');
    return (await this.chooseFolder()) || null;
  }

  private static binding(): ChooseFolderBinding | null {
    const choose = (window as WailsWindow).go?.main?.Desktop?.ChooseFolder;
    return typeof choose === 'function' ? (choose as ChooseFolderBinding) : null;
  }
}
