import { UpdateNotice } from '../../core/api';

/** Title of a notice, which says in words when it is urgent. */
export const noticeTitle = ({ severity, title }: UpdateNotice): string =>
  severity === 'critical' ? `Importante: ${title}` : title;
