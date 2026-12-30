import { Bytes, fromBase64Url, openJson } from '../crypto';
import { StudentProfile } from './profile';

/**
 * Decrypts a student profile. An unreadable one (wrong key, damaged data)
 * gives an empty profile, shown as «—», rather than failing a whole list.
 */
export async function readProfile(
  registryKey: Bytes,
  encryptedProfile: string,
): Promise<StudentProfile> {
  try {
    return await openJson<StudentProfile>(registryKey, fromBase64Url(encryptedProfile));
  } catch {
    return {};
  }
}
