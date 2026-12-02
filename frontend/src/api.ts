import type { Joke, JokeSearchResponse, SearchMode, StandupScript } from './types';
import { rankLocally } from './data';

export class ApiError extends Error {
  constructor(message: string, readonly status: number) {
    super(message);
    this.name = 'ApiError';
  }
}

async function getJSON<T>(url: string, init?: RequestInit): Promise<T> {
  const response = await fetch(url, { ...init, headers: { 'Content-Type': 'application/json', ...(init?.headers ?? {}) } });
  let payload: any;
  try { payload = await response.json(); } catch { payload = null; }
  if (!response.ok) {
    throw new ApiError(payload?.error ?? `Сервер вернул ошибку (${response.status}).`, response.status);
  }
  return payload as T;
}

export async function loadJokes(page = 1, filters: Record<string, string> = {}): Promise<{ jokes: Joke[]; hasMore: boolean }> {
  const query = new URLSearchParams({ page: String(page), limit: '12', ...filters });
  try {
    const result = await getJSON<{ jokes: Joke[]; has_more?: boolean }>(`/api/jokes?${query}`);
    return { jokes: result.jokes, hasMore: result.has_more ?? result.jokes.length === 12 };
  } catch {
    return { jokes: [], hasMore: false };
  }
}

export async function searchJokes(query: string, mode: SearchMode, source: Joke[] = []): Promise<JokeSearchResponse> {
  try {
    return await getJSON<JokeSearchResponse>(`/api/search?q=${encodeURIComponent(query)}&mode=${mode}`);
  } catch {
    const result = rankLocally(query, source, mode);
    return {
      keyword_results: result.keyword,
      semantic_results: result.semantic,
      results: [...result.keyword, ...result.semantic],
      query,
      mode,
      semantic_fallback: false,
    };
  }
}

export async function analyzeJoke(text: string): Promise<{ triggers: string[]; cluster: string }> {
  return getJSON('/api/jokes/analyze', { method: 'POST', body: JSON.stringify({ text }) });
}

export async function submitJoke(text: string, cluster: string, triggers: string[], isAdult = false): Promise<Joke> {
  return getJSON('/api/jokes', { method: 'POST', body: JSON.stringify({ text, cluster, triggers, is_adult: isAdult }) });
}

export async function updateJoke(id: string, input: { text: string; cluster: string; triggers: string[]; isAdult: boolean }): Promise<Joke> {
  return getJSON(`/api/jokes/${encodeURIComponent(id)}`, {
    method: 'PATCH',
    body: JSON.stringify({ text: input.text, cluster: input.cluster, triggers: input.triggers, is_adult: input.isAdult }),
  });
}

export async function updateAdminJoke(id: string, input: { text: string; cluster: string; triggers: string[]; isAdult: boolean }): Promise<Joke> {
  return getJSON(`/api/admin/jokes/${encodeURIComponent(id)}`, {
    method: 'PATCH',
    body: JSON.stringify({ text: input.text, cluster: input.cluster, triggers: input.triggers, is_adult: input.isAdult }),
  });
}

export async function downloadAdminJokesCSV(): Promise<void> {
  const response = await fetch('/api/admin/export-csv', {
    method: 'GET',
    credentials: 'same-origin',
    cache: 'no-store',
    headers: { Accept: 'text/csv' },
  });
  if (!response.ok) {
    let payload: any;
    try { payload = await response.json(); } catch { payload = null; }
    throw new ApiError(payload?.error ?? `Не удалось скачать CSV (${response.status}).`, response.status);
  }

  const blob = await response.blob();
  const disposition = response.headers.get('Content-Disposition') ?? '';
  const filename = disposition.match(/filename="([^"]+)"/i)?.[1] ?? 'jokegalaxy-jokes.csv';
  const objectURL = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = objectURL;
  link.download = filename;
  link.style.display = 'none';
  document.body.append(link);
  link.click();
  link.remove();
  window.setTimeout(() => URL.revokeObjectURL(objectURL), 1000);
}

export async function toggleJokeAction(id: string, action: 'like' | 'favorite'): Promise<void> {
  await getJSON(`/api/jokes/${encodeURIComponent(id)}/${action}`, { method: 'POST', body: '{}' });
}

export async function suggestJokes(story: string): Promise<{ themes: string[]; jokes: Joke[] }> {
  return getJSON('/api/standup/suggest-jokes', { method: 'POST', body: JSON.stringify({ story }) });
}

export async function loadStandupHistory(page = 1): Promise<{ scripts: StandupScript[]; hasMore: boolean }> {
  const query = new URLSearchParams({ page: String(page), limit: '20' });
  const result = await getJSON<{ scripts: StandupScript[]; has_more?: boolean }>(`/api/standup/history?${query}`, { cache: 'no-store' });
  return { scripts: result.scripts ?? [], hasMore: Boolean(result.has_more) };
}

export async function loadStandupDraft(): Promise<StandupScript | null> {
  const result = await getJSON<{ script: StandupScript | null }>('/api/standup/draft', { cache: 'no-store' });
  return result.script ?? null;
}

export async function saveStandupDraft(input: { story: string; style: string; jokeIds: string[] }): Promise<StandupScript> {
  const result = await getJSON<{ script: StandupScript }>('/api/standup/draft', {
    method: 'PUT',
    body: JSON.stringify({ story: input.story, style: input.style, joke_ids: input.jokeIds }),
  });
  return result.script;
}

export async function updateStandupScript(id: string, generatedText: string): Promise<void> {
  await getJSON(`/api/standup/history/${encodeURIComponent(id)}`, {
    method: 'PATCH',
    body: JSON.stringify({ generated_text: generatedText }),
  });
}
