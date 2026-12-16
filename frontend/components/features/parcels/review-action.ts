'use server';
import { refresh } from 'next/cache';
import { api } from '@/lib/api';

export async function saveReview(id: string, _previous: string, form: FormData) {
  const op = form.get('operation');
  const claim = String(form.get('claim'));
  if (!/^[a-f0-9-]{36}$/.test(id) || (op === 'verdict' && !/^[a-f0-9-]{36}$/.test(claim))) return 'Invalid reference';
  const path = op === 'claim' ? 'claims' : op === 'verdict' ? 'claims/' + claim + '/verdicts' : 'auditors';
  const body =
    op === 'claim'
      ? { statement: form.get('statement') }
      : op === 'verdict'
        ? { reason: form.get('reason'), decision: form.get('decision') }
        : { username: form.get('username') };
  if (op !== 'grant' && op !== 'revoke' && op !== 'claim' && op !== 'verdict') return 'Invalid operation';
  const result = await api('/parcels/' + id + '/' + path, { method: op === 'revoke' ? 'DELETE' : 'POST', body });
  if (!result.ok) return result.error;
  refresh();
  return '';
}
