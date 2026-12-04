import { lazy, Suspense, useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import {
  ArrowRight, ArrowUpRight, Bookmark, Check, ChevronDown, ChevronRight, CircleDollarSign,
  Clock3, Compass, Copy, CreditCard, Download, FileText, Heart, Home, Info, LoaderCircle, LockKeyhole,
  Menu, Mic, Plus, Search, Send, Share2, Shield, Sparkles, Star, Tags, ThumbsUp, Upload, UserRound,
  Wand2, X, Zap,
} from 'lucide-react';
const Galaxy = lazy(() => import('./Galaxy').then((module) => ({ default: module.Galaxy })));
import { analyzeJoke, downloadAdminJokesCSV, loadStandupDraft, loadStandupHistory, saveStandupDraft, searchJokes, suggestJokes, submitJoke, toggleJokeAction, updateAdminJoke, updateJoke, updateStandupScript } from './api';
import { clusters, rankLocally, shortClusterName } from './data';
import { copyTextToClipboard } from './clipboard';
import { truncateJokePreview } from './text';
import LegalPages, { type LegalPageKind } from './LegalPages';
import StandupSpeechPlayer from './StandupSpeechPlayer';
import type { Author, Joke, JokeSearchResponse, SearchMode, SortMode, StandupScript } from './types';

const MODE_LABELS: Record<SearchMode, string> = {
  hybrid: 'Гибридный',
  text: 'По тексту',
  semantic: 'По смыслу',
};
// Search lives in the URL so a reload, a service-worker navigation or a browser
// back/forward always restores the same query, mode and result section.
function isSearchMode(value: string | null): value is SearchMode {
  return value === 'hybrid' || value === 'text' || value === 'semantic';
}

function searchStateFromLocation(): { query: string; mode: SearchMode } {
  const params = new URLSearchParams(window.location.search);
  const rawMode = params.get('mode') ?? params.get('search_mode');
  return { query: (params.get('q') ?? '').trim(), mode: isSearchMode(rawMode) ? rawMode : 'hybrid' };
}

// Paths whose canonical is written by the server and must not be rewritten by
// the client, even though React re-renders the same content in place.
const serverCanonicalPaths = new Set(['/', '/jokes', '/rules', '/payments', '/offer', '/requisites']);

function isHomeSearchPath(pathname: string): boolean {
  return pathname === '/' || pathname.startsWith('/tag/') || pathname.startsWith('/cluster/');
}

function pathWithSearch(path: string, query: string, mode: SearchMode): string {
  const url = new URL(path, window.location.origin);
  if (query.trim()) {
    url.searchParams.set('q', query.trim());
    url.searchParams.set('mode', mode);
  } else {
    url.searchParams.delete('q');
    url.searchParams.delete('mode');
  }
  return `${url.pathname}${url.search}${url.hash}`;
}

// Keeps every other query parameter (tag filters, cluster routing) intact and
// only rewrites the search part, so back/forward and reloads can restore it.
function syncSearchInHistory(query: string, mode: SearchMode, method: 'push' | 'replace' = 'push') {
  if (!isHomeSearchPath(window.location.pathname)) return;
  const next = pathWithSearch(`${window.location.pathname}${window.location.search}`, query, mode);
  const current = `${window.location.pathname}${window.location.search}${window.location.hash}`;
  if (next === current) return;
  window.history[method === 'replace' ? 'replaceState' : 'pushState']({}, '', next);
}

function currentHomeHref(): string {
  return isHomeSearchPath(window.location.pathname) ? `${window.location.pathname}${window.location.search}` : '/';
}

const ALL_CLUSTER_SLUGS = clusters.map((cluster) => cluster.slug);

function toggleClusterSlug(current: string[], slug: string): string[] {
  const base = current.length ? current : ALL_CLUSTER_SLUGS;
  const next = base.includes(slug) ? base.filter((item) => item !== slug) : [...base, slug];
  // Every cluster on is the same as no restriction at all — keep the URL clean.
  return next.length === clusters.length ? [] : next;
}

const SEARCH_MODE_DESCRIPTIONS: Record<SearchMode, string> = {
  hybrid: 'По словам и смыслу.',
  text: 'Только по словам и тегам.',
  semantic: 'По близким темам, даже без общих слов.',
};
const SORT_LABELS: Record<SortMode, string> = {
  newest: 'Новые',
  oldest: 'Старые',
  'most-liked': 'Популярные',
  random: 'Вперемежку',
};

const normalizeTrigger = (trigger: string) => trigger.trim().toLocaleLowerCase('ru');
const matchesSelectedTriggers = (joke: Pick<Joke, 'triggers'>, selectedTriggers: string[]) => {
  if (!selectedTriggers.length) return true;
  const selected = new Set(selectedTriggers.map(normalizeTrigger));
  return joke.triggers.some((trigger) => selected.has(normalizeTrigger(trigger)));
};

const STYLE_PRESETS = [
  { id: 'custom', title: 'Свой стиль', subtitle: 'Ваш голос, точная структура', initials: 'ВЫ', color: '#f7cf83', description: 'Сохраняет вашу манеру речи, помогает выстроить сетап и панчлайн.' },
  { id: 'carlin', title: 'Джордж Карлин', subtitle: 'Острая социальная сатира', initials: 'К', color: '#b28cff', description: 'Абсурд правил и слов, точные наблюдения, нарастающий ритм.' },
  { id: 'zhvanetsky', title: 'Михаил Жванецкий', subtitle: 'Тонкая бытовая ирония', initials: 'Ж', color: '#61d8d6', description: 'Короткие афористичные фразы и спокойное недосказанное.' },
  { id: 'carter', title: 'Джуди Картер', subtitle: 'Установка и юмор по «Библии комедии»', initials: 'КТ', color: '#ff779f', description: 'От честной предпосылки и выбранной позиции — к сценке из реальности, комедийному миксу и готовому монологу.' },
] as const;
const ONBOARDING = [
  { icon: Search, eyebrow: '01 / ПОИСК', title: 'Найдите шутку в тему', text: 'Введите ключевые слова или опишите ситуацию. Когда руки заняты, воспользуйтесь голосовым вводом. Карта покажет шутки, близкие по смыслу.' },
  { icon: Sparkles, eyebrow: '02 / СТЕНДАП', title: 'Ваша история — уже материал', text: 'Расскажите личную историю, подберите к ней подходящие шутки и соберите цельный монолог в выбранной манере. На старте вас ждут 50 бесплатных генераций.' },
  { icon: Bookmark, eyebrow: '03 / КОЛЛЕКЦИЯ', title: 'Собирайте своё смешное', text: 'Добавляйте шутки: ИИ предложит смысловые теги и подходящий кластер. Ставьте лайки, сохраняйте избранное и делитесь ссылкой на профиль.' },
  { icon: Compass, eyebrow: '04 / НА ТЕЛЕФОН', title: 'Галактика всегда под рукой', text: 'iPhone: откройте сайт в Safari, нажмите «Поделиться» → «На экран Домой». Android: в Chrome выберите «Установить приложение» или подтвердите предложение об установке.' },
];

function initials(name: string) {
  return name.split(/[\s-]+/).slice(0, 2).map((part) => part[0]).join('').toLocaleUpperCase('ru');
}

function Avatar({ user, size = 'normal' }: { user: Author; size?: 'small' | 'normal' | 'large' }) {
  const colors = ['#f4c46d', '#63d7dd', '#a990ff', '#fb779d', '#6ca9ff'];
  const color = colors[(user.username.length + user.id.length) % colors.length];
  const avatarUrl = user.avatarUrl?.trim();
  const [failedAvatarUrl, setFailedAvatarUrl] = useState<string>();
  return <span className={`avatar avatar-${size}`} style={{ '--avatar-color': color } as React.CSSProperties} aria-label={user.username}>
    <span aria-hidden="true">{initials(user.username)}</span>
    {avatarUrl && failedAvatarUrl !== avatarUrl && <img src={avatarUrl} alt="" loading="lazy" decoding="async" onError={() => setFailedAvatarUrl(avatarUrl)} />}
  </span>;
}

function Toast({ message, onClose }: { message: string; onClose: () => void }) {
  useEffect(() => {
    const timer = window.setTimeout(onClose, 3600);
    return () => window.clearTimeout(timer);
  }, [message, onClose]);
  return <div className="toast" role="status"><span className="toast-mark"><Check size={15} /></span>{message}<button onClick={onClose} aria-label="Закрыть"><X size={15} /></button></div>;
}

function ShareJokeModal({ joke, onClose, onToast }: { joke: Joke; onClose: () => void; onToast: (message: string) => void }) {
  const url = `${window.location.origin}/joke/${encodeURIComponent(joke.id)}`;
  const telegramURL = `https://t.me/share/url?url=${encodeURIComponent(url)}&text=${encodeURIComponent(joke.text)}`;
  const copy = async (text: string, message: string) => {
    try {
      await copyTextToClipboard(text);
      onClose();
      onToast(message);
    } catch {
      onToast('Не удалось скопировать текст. Проверьте разрешение браузера на буфер обмена.');
    }
  };
  const shareWithOtherMessenger = async () => {
    if (typeof navigator.share !== 'function') {
      await copy(joke.text, 'Меню отправки недоступно. Текст скопирован — вставьте его в мессенджер.');
      return;
    }
    try {
      await navigator.share({ title: 'Шутка из Галактики юмора', text: joke.text, url });
      onClose();
    } catch (error) {
      if (error instanceof Error && error.name === 'AbortError') return;
      onToast('Не удалось открыть меню отправки. Попробуйте другой способ.');
    }
  };

  return <ModalFrame onClose={onClose} className="share-joke-modal">
    <div className="modal-header"><span className="modal-orbit-icon"><Share2 size={17} /></span><div><h2>Поделиться</h2></div><button className="modal-close-inline" onClick={onClose} aria-label="Закрыть"><X size={17} /></button></div>
    <p className="modal-intro">Telegram и системное меню отправят текст шутки со ссылкой. Можно скопировать отдельно текст или ссылку.</p>
    <div className="share-joke-actions">
      <a className="button button-primary" href={telegramURL} target="_blank" rel="noreferrer" onClick={onClose}><Send size={15} />Отправить в Telegram<ArrowRight size={14} /></a>
      <button type="button" className="button button-secondary" onClick={() => void shareWithOtherMessenger()}><Share2 size={15} />Отправить в другой мессенджер<ArrowRight size={14} /></button>
      <button type="button" className="button button-secondary" onClick={() => void copy(joke.text, 'Текст шутки скопирован.')}><Copy size={15} />Скопировать текст</button>
      <button type="button" className="button button-ghost" onClick={() => void copy(url, 'Ссылка на шутку скопирована.')}><Copy size={15} />Скопировать только ссылку</button>
    </div>
  </ModalFrame>;
}

function JokeCard({
  joke, compact = false, onLike, onFavorite, onTag, onProfile, onOpen, onShare, onCopy, onEdit,
}: {
  joke: Joke; compact?: boolean; onLike: (id: string) => void; onFavorite: (id: string) => void;
  onTag: (tag: string) => void; onProfile: (id: string) => void; onOpen: (id: string) => void; onShare: (id: string) => void; onCopy: (id: string) => void; onEdit?: (joke: Joke) => void;
}) {
  return <article className={`joke-card ${compact ? 'joke-card-compact' : ''}`}>
    <div className="joke-card-top">
      <button className="author-line" onClick={() => onProfile(joke.author.id)}>
        <Avatar user={joke.author} size="small" />
        <span className="author-name">{joke.author.username}</span>
        <span className="author-dot">·</span>
        <span className="joke-time"><Clock3 size={11} />{new Intl.DateTimeFormat('ru-RU', { day: 'numeric', month: 'short' }).format(new Date(joke.createdAt))}</span>
      </button>
      <div className="joke-card-badges">
        {joke.isAdult && <span className="adult-badge" aria-label="Для взрослых, 18+">18+</span>}
        <button className="cluster-badge" style={{ '--cluster-color': joke.cluster.color } as React.CSSProperties} onClick={() => onTag(`cluster:${joke.cluster.slug}`)}>
          <span className="cluster-dot" />{joke.cluster.name}
        </button>
      </div>
    </div>
    <button className="joke-text-button" onClick={() => onOpen(joke.id)} aria-label="Открыть шутку">
      <p className="joke-copy">{truncateJokePreview(joke.text)}</p>
    </button>
    <div className="joke-tags" aria-label="Теги шутки">
      {joke.triggers.slice(0, compact ? 3 : 5).map((tag) => <button key={tag} className="tag-pill" onClick={() => onTag(tag)}>#{tag}</button>)}
      {joke.triggers.length > (compact ? 3 : 5) && <span className="tag-extra">+{joke.triggers.length - (compact ? 3 : 5)}</span>}
    </div>
    <div className="joke-card-bottom">
      <div className="joke-actions">
        <button type="button" className={`icon-action like-action ${joke.liked ? 'is-active' : ''}`} onClick={() => onLike(joke.id)} aria-label={joke.liked ? 'Убрать лайк' : 'Поставить лайк'} aria-pressed={Boolean(joke.liked)}>
          <Heart size={16} fill={joke.liked ? 'currentColor' : 'none'} /><span>{joke.likesCount}</span>
        </button>
        <button type="button" className={`icon-action ${joke.favorited ? 'is-active save-action' : ''}`} onClick={() => onFavorite(joke.id)} aria-label={joke.favorited ? 'Убрать из избранного' : 'В избранное'} aria-pressed={Boolean(joke.favorited)}>
          <Bookmark size={15} fill={joke.favorited ? 'currentColor' : 'none'} /><span>{joke.favoritesCount}</span>
        </button>
      </div>
      <div className="card-right-actions"><button type="button" className="card-share" onClick={() => onCopy(joke.id)} aria-label="Скопировать текст шутки" title="Скопировать текст"><Copy size={14} /></button><button type="button" className="card-share" onClick={() => onShare(joke.id)} aria-label="Поделиться" title="Поделиться"><Share2 size={14} /></button>{onEdit && <button type="button" className="card-edit" onClick={() => onEdit(joke)}>Изменить</button>}<button type="button" className="text-link joke-detail-link" onClick={() => onOpen(joke.id)}>Открыть <ArrowUpRight size={14} /></button></div>
    </div>
  </article>;
}

function EmptyState({ title, text, onClick, button }: { title: string; text: string; onClick?: () => void; button?: string }) {
  return <div className="empty-state"><span className="empty-icon"><Sparkles size={20} /></span><h3>{title}</h3><p>{text}</p>{button && onClick && <button className="button button-secondary button-small" onClick={onClick}>{button}<ArrowRight size={14} /></button>}</div>;
}

function App() {
  const [page, setPage] = useState<'home' | 'standup' | 'favorites' | 'profile' | 'detail' | 'admin' | 'legal' | 'seo'>('home');
  const [legalPage, setLegalPage] = useState<LegalPageKind>('payments');
  // Real deployed origin from the server; the placeholder is only for local SPA runs.
  const [siteUrl, setSiteUrl] = useState(`${window.location.protocol}//${window.location.host}`);
  const [profileId, setProfileId] = useState('me');
  const [detailId, setDetailId] = useState('');
  const [allJokes, setAllJokes] = useState<Joke[]>([]);
  const [selectedJoke, setSelectedJoke] = useState<Joke | null>(null);
  const [popularTriggers, setPopularTriggers] = useState<string[]>([]);
  const [hoveredJoke, setHoveredJoke] = useState<Joke | null>(null);
  const [visibleCount, setVisibleCount] = useState(8);
  const [serverPage, setServerPage] = useState(1);
  const [serverHasMore, setServerHasMore] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);
  const [mapCollectionLoading, setMapCollectionLoading] = useState(false);
  const [mapCollectionCount, setMapCollectionCount] = useState<number | null>(null);
  const [mapCollectionError, setMapCollectionError] = useState('');
  const [mapRefreshRequest, setMapRefreshRequest] = useState(0);
  const [searchText, setSearchText] = useState('');
  const [submittedQuery, setSubmittedQuery] = useState('');
  const [searchMode, setSearchMode] = useState<SearchMode>('hybrid');
  const [searchResponse, setSearchResponse] = useState<JokeSearchResponse | null>(null);
  const [isSearching, setIsSearching] = useState(false);
  const [sortMode, setSortMode] = useState<SortMode>('newest');
  // Clusters are selected by default; `null` means "not touched yet", which is
  // treated as every cluster being on. Choosing "All" stores the full list.
  const [clusterFilters, setClusterFilters] = useState<string[]>(ALL_CLUSTER_SLUGS);
  const [activeTriggers, setActiveTriggers] = useState<string[]>([]);
  const [onlyMine, setOnlyMine] = useState(false);
  const [showOnboarding, setShowOnboarding] = useState(false);
  const [onboardingStep, setOnboardingStep] = useState(0);
  const [toastMessage, setToastMessage] = useState('');
  const [showAddModal, setShowAddModal] = useState(false);
  const [editingJoke, setEditingJoke] = useState<Joke | null>(null);
  const [sharingJoke, setSharingJoke] = useState<Joke | null>(null);
  const [showCreditsModal, setShowCreditsModal] = useState(false);
  const [showMobileMenu, setShowMobileMenu] = useState(false);
  const [installPrompt, setInstallPrompt] = useState<any>(null);
  const [currentUser, setCurrentUser] = useState<Author | null>(null);
  const [authChecked, setAuthChecked] = useState(false);
  const [publicProfile, setPublicProfile] = useState<Author | null>(null);
  const [backendAvailable, setBackendAvailable] = useState(false);
  const [credits, setCredits] = useState(0);
  const sentinelRef = useRef<HTMLDivElement>(null);
  const searchInputRef = useRef<HTMLInputElement>(null);
  const searchRequestRef = useRef(0);
  const lastHomeHrefRef = useRef('/');
  const searchResponseRef = useRef<JokeSearchResponse | null>(null);
  const [pendingSearch, setPendingSearch] = useState<{ query: string; mode: SearchMode } | null>(null);
  const mapLoadedRequestRef = useRef<number | null>(null);

  useEffect(() => { searchResponseRef.current = searchResponse; }, [searchResponse]);
  const showToast = useCallback((message: string) => setToastMessage(message), []);
  const refreshPopularTriggers = useCallback(async () => {
    try {
      const response = await fetch('/api/triggers');
      if (!response.ok) throw new Error('Не удалось получить теги.');
      const payload = await response.json();
      setPopularTriggers(Array.isArray(payload.triggers) ? payload.triggers.map((item: { tag?: string }) => item.tag).filter((tag: unknown): tag is string => typeof tag === 'string' && tag.length > 0) : []);
    } catch { setPopularTriggers([]); }
  }, []);

  const restoreSearchState = useCallback((query: string, mode: SearchMode) => {
    setSearchText(query);
    setSearchMode(mode);
    lastHomeHrefRef.current = currentHomeHref();
    if (!query) {
      searchRequestRef.current += 1;
      setSubmittedQuery('');
      setSearchResponse(null);
      setIsSearching(false);
      return;
    }
    const answered = searchResponseRef.current;
    setSubmittedQuery(query);
    if (answered?.query === query && answered?.mode === mode) return;
    setPendingSearch({ query, mode });
  }, []);

  // The server prints the site graph and the public site URL into "/".
  // Copy the graph into <head> so the structured data survives client-side
  // navigation, and reuse the real site URL instead of a hardcoded domain.
  useEffect(() => {
    const raw = document.getElementById('site-config')?.textContent;
    if (!raw) return;
    try {
      const graph = JSON.parse(raw) as { url?: string };
      const siteUrl = (graph.url ?? '').replace(/\/$/, '');
      if (siteUrl) setSiteUrl(siteUrl);
      if (!document.head.querySelector('script[type="application/ld+json"][data-site-graph]')) {
        const script = document.createElement('script');
        script.type = 'application/ld+json';
        script.setAttribute('data-site-graph', '');
        script.textContent = raw;
        document.head.appendChild(script);
      }
    } catch { /* the server block is optional */ }
  }, []);

  const readLocation = useCallback(() => {
    const path = window.location.pathname;
    const parts = path.split('/').filter(Boolean).map(decodeURIComponent);
    const queryTags = new URLSearchParams(window.location.search).getAll('tag');
    const routeTag = parts[0] === 'tag' ? parts[1] : '';
    const searchState = searchStateFromLocation();
    if (parts[0] === 'joke' && parts[1]) { setPage('detail'); setDetailId(parts[1]); return; }
    if (parts[0] === 'user' && parts[1]) { setPage('profile'); setProfileId(parts[1]); return; }
    if (parts[0] === 'admin') { setPage('admin'); return; }
    if (parts[0] === 'payments' || parts[0] === 'offer' || parts[0] === 'requisites' || parts[0] === 'rules') { setLegalPage(parts[0]); setPage('legal'); return; }
    if (parts[0] === 'seo') { setPage('seo'); return; }
    if (parts[0] === 'standup') { setPage('standup'); return; }
    if (parts[0] === 'favorites') { setPage('favorites'); return; }
    if (parts[0] === 'cluster' && parts[1]) {
      setPage('home');
      setClusterFilters([parts[1]]);
      setActiveTriggers([]);
      restoreSearchState(searchState.query, searchState.mode);
      return;
    }
    if (routeTag || queryTags.length) {
      const routeTags = queryTags.length ? queryTags : routeTag ? [routeTag] : [];
      const uniqueTags = [...new Map(routeTags.map((tag) => [normalizeTrigger(tag), tag])).values()];
      setPage('home');
      setActiveTriggers(uniqueTags);
      setClusterFilters([]);
      restoreSearchState(searchState.query, searchState.mode);
      return;
    }
    setPage('home');
    if (!parts.length) { setActiveTriggers([]); setClusterFilters([]); }
    restoreSearchState(searchState.query, searchState.mode);
  }, [restoreSearchState]);

  useEffect(() => {
    if ('scrollRestoration' in window.history) window.history.scrollRestoration = 'manual';
  }, []);

  const navigate = useCallback((path: string) => {
    window.history.pushState({}, '', path);
    readLocation();
    setShowMobileMenu(false);
    window.scrollTo({ top: 0, behavior: 'smooth' });
  }, [readLocation]);

  useEffect(() => {
    readLocation();
    const handlePop = () => readLocation();
    window.addEventListener('popstate', handlePop);
    localStorage.removeItem('jg-credits');
    void refreshPopularTriggers();
    const initialParts = window.location.pathname.split('/').filter(Boolean).map(decodeURIComponent);
    const isLegalLandingPage = ['payments', 'offer', 'requisites', 'rules', 'seo'].includes(initialParts[0] ?? '');
    const seen = localStorage.getItem('jg-onboarding-complete');
    if (!seen && !isLegalLandingPage) setShowOnboarding(true);
    const handleInstall = (event: Event) => { event.preventDefault(); setInstallPrompt(event); };
    window.addEventListener('beforeinstallprompt', handleInstall);
    const initialParams = new URLSearchParams({ page: '1', limit: '50' });
    if (initialParts[0] === 'cluster' && initialParts[1]) initialParams.set('cluster', initialParts[1]);
    if (initialParts[0] === 'tag' && initialParts[1]) initialParams.set('tag', initialParts[1]);
    if (initialParts[0] === 'user' && initialParts[1] && initialParts[1] !== 'me') initialParams.set('author', initialParts[1]);
    fetch(`/api/jokes?${initialParams}`)
      .then((response) => response.ok ? response.json() : null)
      .then((payload) => {
        if (payload && Array.isArray(payload.jokes)) {
          setAllJokes((current) => {
            const merged = new Map(current.map((item) => [item.id, item]));
            payload.jokes.forEach((item: Joke) => merged.set(item.id, item));
            return [...merged.values()];
          });
          setSelectedJoke(payload.jokes[0] ?? null);
          setServerPage(payload.page ?? 1);
          setServerHasMore(Boolean(payload.has_more));
        }
      }).catch(() => undefined);
    fetch('/api/me').then((response) => {
      if (!response.ok) throw new Error('Сервер приложения недоступен.');
      setBackendAvailable(true);
      return response.json();
    }).then((payload) => {
      if (payload?.authenticated && payload.user) {
        const rawUser = payload.user;
        const account: Author = {
          id: String(rawUser.id),
          username: rawUser.username || 'Пользователь',
          avatarUrl: rawUser.avatar_url || rawUser.avatarUrl,
          email: rawUser.email || '',
          role: rawUser.role || 'user',
          bio: rawUser.bio || '',
          createdAt: rawUser.created_at,
          age: Number.isFinite(Number(rawUser.age)) ? Number(rawUser.age) : undefined,
          ageKnown: typeof rawUser.age_known === 'boolean' ? rawUser.age_known : undefined,
        };
        setCurrentUser(account);
        setCredits(Number.isFinite(Number(rawUser.standup_credits)) ? Number(rawUser.standup_credits) : 0);
        if (rawUser.onboarding_completed) {
          localStorage.setItem('jg-onboarding-complete', 'true');
          setShowOnboarding(false);
        } else {
          localStorage.removeItem('jg-onboarding-complete');
          setOnboardingStep(0);
          setShowOnboarding(!isLegalLandingPage);
        }
      } else {
        setCurrentUser(null);
        setCredits(0);
      }
    }).catch(() => { setBackendAvailable(false); setCurrentUser(null); setCredits(0); }).finally(() => setAuthChecked(true));
    return () => {
      window.removeEventListener('popstate', handlePop);
      window.removeEventListener('beforeinstallprompt', handleInstall);
    };
  }, [readLocation, refreshPopularTriggers]);

  useEffect(() => {
    if (page !== 'admin' || !authChecked || currentUser?.role === 'admin') return;
    showToast('Панель редакции доступна только администратору.');
    navigate('/');
  }, [page, authChecked, currentUser?.role, navigate, showToast]);

  useEffect(() => {
    if (!backendAvailable || page !== 'home') return;
    if (mapLoadedRequestRef.current === mapRefreshRequest) {
      setServerHasMore(false);
      return;
    }
    const controller = new AbortController();
    let active = true;
    setMapCollectionLoading(true);
    setMapCollectionError('');

    const loadMapCollection = async () => {
      try {
        const response = await fetch('/api/map/jokes?page=1&limit=10000', { signal: controller.signal, cache: 'no-store' });
        const payload = await response.json().catch(() => null);
        if (!response.ok) {
          const detail = typeof payload?.error === 'string' ? payload.error : `HTTP ${response.status}`;
          throw new Error(`Не удалось загрузить коллекцию карты (${detail}).`);
        }
        if (!Array.isArray(payload?.jokes)) throw new Error('Сервер вернул некорректный список шуток.');
        const collection = new Map<string, Joke>();
        payload.jokes.forEach((joke: Joke) => collection.set(joke.id, joke));
        if (!active) return;
        mapLoadedRequestRef.current = mapRefreshRequest;
        setMapCollectionCount(collection.size);
        setMapCollectionError(payload.has_more ? 'Сервер сообщил, что записей больше лимита 10 000.' : '');
        setAllJokes((current) => {
          const merged = new Map(collection);
          current.forEach((joke) => merged.set(joke.id, joke));
          return [...merged.values()];
        });
        setServerHasMore(false);
      } catch (error) {
        if (!active || controller.signal.aborted) return;
        const message = error instanceof Error ? error.message : '';
        setMapCollectionError(message === 'Failed to fetch' ? 'Не удалось связаться с сервером карты.' : message || 'Не удалось загрузить коллекцию карты.');
      } finally {
        if (active) setMapCollectionLoading(false);
      }
    };

    void loadMapCollection();
    return () => {
      active = false;
      controller.abort();
    };
  }, [backendAvailable, page, mapRefreshRequest]);

  useEffect(() => {
    if (page !== 'profile') { setPublicProfile(null); return; }
    const targetID = profileId === 'me' ? currentUser?.id : profileId;
    const isMyProfile = Boolean(currentUser && targetID === currentUser.id);
    if (!targetID || (!backendAvailable && !isMyProfile)) { setPublicProfile(null); return; }
    const controller = new AbortController();
    if (!isMyProfile) setPublicProfile(null);
    const loadProfile = async () => {
      try {
        if (!isMyProfile) {
          const response = await fetch(`/api/users/${encodeURIComponent(targetID)}`, { signal: controller.signal });
          if (!response.ok) return;
          const payload = await response.json();
          const rawUser = payload.user ?? payload;
          setPublicProfile({
            id: String(rawUser.id), username: rawUser.username || 'Пользователь',
            avatarUrl: rawUser.avatar_url || rawUser.avatarUrl, bio: rawUser.bio || '',
            createdAt: rawUser.created_at, jokesCount: Number(rawUser.jokes_count ?? 0), totalLikes: Number(rawUser.likes_count ?? 0),
          });
        }
        if (!backendAvailable) return;
        const jokesResponse = await fetch(`/api/jokes?author=${encodeURIComponent(targetID)}&page=1&limit=50`, { signal: controller.signal });
        if (!jokesResponse.ok) return;
        const jokesPayload = await jokesResponse.json();
        const batch: Joke[] = Array.isArray(jokesPayload.jokes) ? jokesPayload.jokes : [];
        setAllJokes((current) => {
          const merged = new Map(current.map((item) => [item.id, item]));
          batch.forEach((item) => merged.set(item.id, item));
          return [...merged.values()];
        });
        setServerPage(jokesPayload.page ?? 1);
        setServerHasMore(Boolean(jokesPayload.has_more));
      } catch { /* A cached profile or the server-rendered card remains available offline. */ }
    };
    void loadProfile();
    return () => controller.abort();
  }, [page, profileId, currentUser?.id, backendAvailable]);

  useEffect(() => {
    if (!backendAvailable || page !== 'home') return;
    const hasFilter = Boolean(clusterFilters.length && clusterFilters.length < clusters.length) || activeTriggers.length > 0 || (onlyMine && Boolean(currentUser));
    if (!hasFilter) return;
    const controller = new AbortController();
    const tagFilters: Array<string | undefined> = activeTriggers.length ? activeTriggers : [undefined];
    Promise.all(tagFilters.map(async (tag) => {
      const params = new URLSearchParams({ page: '1', limit: '50' });
      if (clusterFilters.length === 1) params.set('cluster', clusterFilters[0]);
      if (tag) params.set('tag', tag);
      if (onlyMine && currentUser) params.set('author', currentUser.id);
      const response = await fetch(`/api/jokes?${params}`, { signal: controller.signal });
      return response.ok ? response.json() : null;
    })).then((payloads) => {
      const validPayloads = payloads.filter((payload) => payload && Array.isArray(payload.jokes));
      if (!validPayloads.length) return;
      setAllJokes((current) => {
        const merged = new Map(current.map((item) => [item.id, item]));
        validPayloads.forEach((payload) => payload.jokes.forEach((item: Joke) => merged.set(item.id, item)));
        return [...merged.values()];
      });
      setServerPage(1);
      setServerHasMore(validPayloads.some((payload) => Boolean(payload.has_more)));
    }).catch(() => undefined);
    return () => controller.abort();
  }, [backendAvailable, page, clusterFilters, activeTriggers, onlyMine, currentUser?.id]);

  useEffect(() => {
    if (page !== 'favorites' || !backendAvailable) return;
    if (!currentUser) { setServerHasMore(false); return; }
    const controller = new AbortController();
    fetch('/api/jokes?page=1&limit=50&favorites=true', { signal: controller.signal }).then((response) => response.ok ? response.json() : null).then((payload) => {
      if (!payload || !Array.isArray(payload.jokes)) return;
      setAllJokes((current) => {
        const merged = new Map(current.map((item) => [item.id, item]));
        payload.jokes.forEach((item: Joke) => merged.set(item.id, item));
        return [...merged.values()];
      });
      setServerPage(payload.page ?? 1);
      setServerHasMore(Boolean(payload.has_more));
    }).catch(() => undefined);
    return () => controller.abort();
  }, [page, backendAvailable, currentUser?.id]);

  const loadMoreServer = useCallback(async () => {
    if (!serverHasMore || loadingMore) return;
    setLoadingMore(true);
    const nextPage = serverPage + 1;
    const tagFilters: Array<string | undefined> = page === 'home' && activeTriggers.length ? activeTriggers : [undefined];
    try {
      const payloads = await Promise.all(tagFilters.map(async (tag) => {
        const params = new URLSearchParams({ page: String(nextPage), limit: '50' });
        if (page === 'home') {
          if (clusterFilters.length === 1) params.set('cluster', clusterFilters[0]);
          if (tag) params.set('tag', tag);
          if (onlyMine && currentUser) params.set('author', currentUser.id);
        } else if (page === 'favorites') {
          params.set('favorites', 'true');
        } else if (page === 'profile') {
          const authorID = profileId === 'me' ? currentUser?.id : profileId;
          if (authorID) params.set('author', authorID);
        }
        const response = await fetch(`/api/jokes?${params}`);
        if (!response.ok) throw new Error('Подгрузка недоступна');
        return response.json();
      }));
      const batch: Joke[] = payloads.flatMap((payload) => Array.isArray(payload.jokes) ? payload.jokes : []);
      setAllJokes((current) => {
        const merged = new Map(current.map((joke) => [joke.id, joke]));
        batch.forEach((joke) => merged.set(joke.id, joke));
        return [...merged.values()];
      });
      setServerPage(nextPage);
      setServerHasMore(payloads.some((payload) => Boolean(payload.has_more)));
    } catch { setServerHasMore(false); }
    finally { setLoadingMore(false); }
  }, [serverHasMore, loadingMore, serverPage, page, clusterFilters, activeTriggers, onlyMine, currentUser, profileId]);

  const finishOnboarding = () => {
    localStorage.setItem('jg-onboarding-complete', 'true');
    setShowOnboarding(false);
    fetch('/api/onboarding/complete', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' }).catch(() => undefined);
  };

  const startVoice = (setter: (value: string) => void, current = '') => {
    const speechWindow = window as Window & { SpeechRecognition?: new () => any; webkitSpeechRecognition?: new () => any };
    const Speech = speechWindow.SpeechRecognition || speechWindow.webkitSpeechRecognition;
    if (!Speech) { showToast('Голосовой ввод не поддерживается этим браузером. Можно ввести текст вручную.'); return; }
    const recognition = new Speech();
    recognition.lang = 'ru-RU';
    recognition.interimResults = false;
    recognition.maxAlternatives = 1;
    recognition.onresult = (event: any) => {
      const transcript = event.results?.[0]?.[0]?.transcript ?? '';
      setter(current ? `${current} ${transcript}` : transcript);
    };
    recognition.onerror = () => showToast('Не удалось распознать речь. Проверьте доступ к микрофону.');
    recognition.start();
    showToast('Слушаю… Говорите по-русски.');
  };

  const hasKnownAge = currentUser?.ageKnown ?? (currentUser?.age !== undefined && currentUser.age !== 0);
  const allowAdultJokes = !currentUser || !hasKnownAge || (currentUser.age ?? 0) >= 18;
  const visibleJokes = useMemo(() => allJokes.filter((joke) => !joke.isAdult || allowAdultJokes), [allJokes, allowAdultJokes]);

  const runSearch = async (query = searchText, mode = searchMode, options: { syncURL?: boolean } = {}) => {
    const requestID = ++searchRequestRef.current;
    const trimmed = query.trim();
    if (!trimmed) {
      setSubmittedQuery('');
      setSearchResponse(null);
      setIsSearching(false);
      if (options.syncURL !== false) syncSearchInHistory('', mode);
      return;
    }
    setSubmittedQuery(trimmed);
    setIsSearching(true);
    if (options.syncURL !== false) {
      syncSearchInHistory(trimmed, mode);
      lastHomeHrefRef.current = currentHomeHref();
    }
    try {
      let result: JokeSearchResponse;
      try {
        result = await searchJokes(trimmed, mode, visibleJokes);
        if (!result.keyword_results?.length && !result.semantic_results?.length) {
          const local = rankLocally(trimmed, visibleJokes, mode);
          result = { keyword_results: local.keyword, semantic_results: local.semantic, query: trimmed, mode, semantic_fallback: result.semantic_fallback };
        }
      } catch {
        const local = rankLocally(trimmed, visibleJokes, mode);
        result = { keyword_results: local.keyword, semantic_results: local.semantic, query: trimmed, mode };
      }
      if (requestID !== searchRequestRef.current) return;
      setSearchResponse(result);
      const allMatches = [...(result.keyword_results ?? []), ...(result.semantic_results ?? [])];
      if (allMatches.length) {
        setAllJokes((current) => {
          const merged = new Map(current.map((item) => [item.id, item]));
          allMatches.forEach((item) => merged.set(item.id, item));
          return [...merged.values()];
        });
      }
      const matches = allMatches.filter((joke) => matchesSelectedTriggers(joke, activeTriggers));
      const first = matches[0];
      if (first) setSelectedJoke(first);
      if (!first) showToast(activeTriggers.length ? 'По выбранным тегам совпадений пока нет. Попробуйте снять часть фильтров.' : 'Пока не нашли совпадений. Попробуйте переформулировать запрос.');
    } finally {
      if (requestID === searchRequestRef.current) setIsSearching(false);
    }
  };

  // A reload or a back/forward navigation restores the query from the URL and
  // re-runs it here, so the results section never comes back empty.
  useEffect(() => {
    if (!pendingSearch) return;
    setPendingSearch(null);
    void runSearch(pendingSearch.query, pendingSearch.mode, { syncURL: false });
  }, [pendingSearch]);

  const visibleSearchResponse = useMemo(() => {
    if (!searchResponse) return null;
    const visible = (items: Joke[] | undefined) => (items ?? []).filter((joke) => !joke.isAdult || allowAdultJokes);
    return { ...searchResponse, keyword_results: visible(searchResponse.keyword_results), semantic_results: visible(searchResponse.semantic_results), results: visible(searchResponse.results) };
  }, [searchResponse, allowAdultJokes]);

  const allSearchResultIds = useMemo(() => new Set([
    ...(visibleSearchResponse?.keyword_results ?? []).filter((joke) => matchesSelectedTriggers(joke, activeTriggers)).map((joke) => joke.id),
    ...(visibleSearchResponse?.semantic_results ?? []).filter((joke) => matchesSelectedTriggers(joke, activeTriggers)).map((joke) => joke.id),
  ]), [visibleSearchResponse, activeTriggers]);

  const filteredJokes = useMemo(() => {
    let list = [...visibleJokes];
    if (clusterFilters.length) list = list.filter((joke) => clusterFilters.includes(joke.cluster.slug));
    list = list.filter((joke) => matchesSelectedTriggers(joke, activeTriggers));
    if (onlyMine) list = currentUser ? list.filter((joke) => joke.author.id === currentUser.id) : [];
    if (page === 'favorites') list = list.filter((joke) => joke.favorited);
    if (page === 'profile' && profileId !== 'me') list = list.filter((joke) => joke.author.id === profileId);
    switch (sortMode) {
      case 'oldest': list.sort((a, b) => new Date(a.createdAt).getTime() - new Date(b.createdAt).getTime()); break;
      case 'most-liked': list.sort((a, b) => b.likesCount - a.likesCount); break;
      case 'random':
        for (let index = list.length - 1; index > 0; index -= 1) {
          const other = Math.floor(Math.random() * (index + 1));
          [list[index], list[other]] = [list[other], list[index]];
        }
        break;
      default: list.sort((a, b) => new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime());
    }
    return list;
  }, [visibleJokes, clusterFilters, activeTriggers, onlyMine, page, profileId, sortMode, currentUser]);

  useEffect(() => { setVisibleCount(8); }, [page, clusterFilters, activeTriggers, onlyMine, sortMode, submittedQuery]);

  useEffect(() => {
    if (page !== 'home' && page !== 'favorites' && page !== 'profile') return;
    const element = sentinelRef.current;
    if (!element) return;
    const observer = new IntersectionObserver((entries) => {
      if (entries.some((entry) => entry.isIntersecting)) setVisibleCount((count) => Math.min(count + 6, filteredJokes.length));
    }, { rootMargin: '240px' });
    observer.observe(element);
    return () => observer.disconnect();
  }, [page, filteredJokes.length]);

  const toggleLike = (id: string) => {
    if (backendAvailable && !currentUser) { showToast('Войдите через Яндекс ID, чтобы ставить лайки.'); return; }
    setAllJokes((current) => current.map((joke) => joke.id === id
      ? { ...joke, liked: !joke.liked, likesCount: joke.likesCount + (joke.liked ? -1 : 1) }
      : joke));
    if (currentUser) toggleJokeAction(id, 'like').catch(() => showToast('Не удалось сохранить лайк. Попробуйте ещё раз.'));
  };
  const toggleFavorite = (id: string) => {
    if (backendAvailable && !currentUser) { showToast('Войдите через Яндекс ID, чтобы сохранять шутки.'); return; }
    setAllJokes((current) => current.map((joke) => joke.id === id
      ? { ...joke, favorited: !joke.favorited, favoritesCount: joke.favoritesCount + (joke.favorited ? -1 : 1) }
      : joke));
    if (currentUser) toggleJokeAction(id, 'favorite').catch(() => showToast('Не удалось сохранить шутку. Попробуйте ещё раз.'));
    showToast('Сохранено в вашей коллекции.');
  };
  const openJoke = (id: string) => {
    const joke = visibleJokes.find((item) => item.id === id);
    if (joke) setSelectedJoke(joke);
    setDetailId(id);
    navigate(`/joke/${encodeURIComponent(id)}`);
  };
  const openProfile = (id: string) => navigate(`/user/${encodeURIComponent(id)}`);
  // Tags behave exactly like the cluster pills: a checkbox-style filter for the
  // feed and the current search. No route change, no scroll jump.
  const openTag = (value: string) => {
    const alreadySelected = activeTriggers.some((trigger) => normalizeTrigger(trigger) === normalizeTrigger(value));
    const nextTriggers = alreadySelected
      ? activeTriggers.filter((trigger) => normalizeTrigger(trigger) !== normalizeTrigger(value))
      : [...activeTriggers, value];
    setActiveTriggers(nextTriggers);
    if (page === 'home') {
      const url = new URL(window.location.href);
      url.searchParams.delete('tag');
      nextTriggers.forEach((tag) => url.searchParams.append('tag', tag));
      window.history.replaceState({}, '', `${url.pathname}${url.search}${url.hash}`);
    }
  };
  // Cluster navigation for the "cluster:" pseudo-tag (cards, detail page).
  const openCluster = (value: string) => navigate(`/cluster/${value.slice('cluster:'.length)}`);
  const openTagOrCluster = (value: string) => {
    if (value.startsWith('cluster:')) { openCluster(value); return; }
    openTag(value);
  };
  const clearTagFilters = () => {
    setActiveTriggers([]);
    if (page !== 'home') return;
    const url = new URL(window.location.href);
    url.searchParams.delete('tag');
    window.history.replaceState({}, '', `${url.pathname}${url.search}${url.hash}`);
  };
  const shareJoke = (id: string) => {
    const joke = visibleJokes.find((item) => item.id === id);
    if (!joke) { showToast('Не удалось загрузить шутку для отправки.'); return; }
    setSharingJoke(joke);
  };
  const copyJoke = async (id: string) => {
    const joke = allJokes.find((item) => item.id === id);
    if (!joke) { showToast('Не удалось загрузить шутку для копирования.'); return; }
    try {
      await copyTextToClipboard(joke.text);
      showToast('Текст шутки скопирован.');
    } catch {
      showToast('Не удалось скопировать текст. Проверьте разрешение браузера на буфер обмена.');
    }
  };

  const closeAddModal = () => { setShowAddModal(false); setEditingJoke(null); };
  const startEditJoke = (joke: Joke) => { setShowAddModal(false); setEditingJoke(joke); };
  const handleInstall = async () => {
    if (installPrompt) { await installPrompt.prompt(); setInstallPrompt(null); return; }
    setOnboardingStep(3); setShowOnboarding(true);
  };

  const signOut = async () => {
    if (backendAvailable) {
      try {
        const response = await fetch('/auth/logout', { method: 'POST' });
        if (!response.ok) throw new Error('Сервер не подтвердил выход.');
      } catch { showToast('Не удалось связаться с сервером. Попробуйте выйти ещё раз.'); return; }
    }
    setCurrentUser(null);
    setAllJokes((current) => current.filter((joke) => !joke.isAdult));
    setSearchResponse(null);
    setSelectedJoke((current) => current?.isAdult ? null : current);
    setHoveredJoke((current) => current?.isAdult ? null : current);
    setMapCollectionCount(null);
    mapLoadedRequestRef.current = null;
    void refreshPopularTriggers();
    setProfileId('me');
    navigate('/user/me');
    setCredits(0);
    localStorage.removeItem('jg-credits');
    showToast('Вы вышли из аккаунта.');
  };

  const currentProfile = useMemo<Author | null>(() => {
    if (profileId === 'me' || currentUser?.id === profileId) return currentUser;
    if (publicProfile?.id === profileId) return publicProfile;
    return visibleJokes.find((joke) => joke.author.id === profileId)?.author ?? null;
  }, [profileId, visibleJokes, currentUser, publicProfile]);
  const detailJoke = visibleJokes.find((joke) => joke.id === detailId) ?? null;

  // Keep the document title and meta description in sync with SPA navigation:
  // crawlers read the server-rendered documents, while browsers and previews
  // show the title of the page the visitor actually opened.
  useEffect(() => {
    const cluster = clusterFilters.length === 1 ? clusters.find((item) => item.slug === clusterFilters[0]) : undefined;
    const clusterPage = window.location.pathname.startsWith('/cluster/') ? cluster : undefined;
    const titles: Record<string, string> = {
      home: submittedQuery ? `Поиск: ${submittedQuery} — Галактика юмора` : 'Галактика юмора — русские шутки, каламбуры и стендап',
      standup: 'Студия стендапа — Галактика юмора',
      favorites: 'Избранное — Галактика юмора',
      profile: currentProfile ? `${currentProfile.username} — профиль в Галактике юмора` : 'Профиль — Галактика юмора',
      detail: detailJoke ? `${detailJoke.text.split('\n')[0].slice(0, 70)} — Галактика юмора` : 'Шутка — Галактика юмора',
      admin: 'Панель редакции — Галактика юмора',
      seo: 'Проверка индексации — Галактика юмора',
    };
    const descriptions: Record<string, string> = {
      home: 'Галактика шуток: ищите юмор по словам и смыслу, исследуйте кластеры и создавайте стендап из своих историй.',
      standup: 'Соберите стендап-монолог из своих историй и шуток Галактики юмора.',
      favorites: 'Шутки, сохранённые в избранное в Галактике юмора.',
      profile: 'Публичный профиль автора шуток в Галактике юмора.',
      detail: 'Шутка из Галактики юмора: оценка, автор, кластер и похожие публикации.',
      admin: 'Панель редакции JokeGalaxy.',
      seo: 'Проверка мета-тегов подтверждения, IndexNow и карты сайта JokeGalaxy.',
    };
    const legalTitles: Record<string, string> = { payments: 'Тарифы и оплата — Галактика юмора', offer: 'Публичная оферта — Галактика юмора', requisites: 'Реквизиты и контакты — Галактика юмора', rules: 'Правила сообщества — Галактика юмора' };
    const legalDescriptions: Record<string, string> = {
      payments: 'Тарифы и порядок получения цифровых генераций стендапа в JokeGalaxy.',
      offer: 'Условия покупки цифровых генераций для Студии стендапа JokeGalaxy.',
      requisites: 'Реквизиты исполнителя и контакты поддержки JokeGalaxy.',
      rules: 'Что можно публиковать в JokeGalaxy: запреты, пометка 18+, модерация, жалобы и авторские права.',
    };
    const title = page === 'legal' ? legalTitles[legalPage] : clusterPage ? `${clusterPage.name} — русские шутки и каламбуры` : titles[page] ?? titles.home;
    const description = page === 'legal' ? legalDescriptions[legalPage] : clusterPage ? `Русские шутки на тему «${clusterPage.name}»: ${clusterPage.description}` : descriptions[page] ?? descriptions.home;
    document.title = title;
    const setMeta = (selector: string, create: () => HTMLMetaElement, attr: 'name' | 'property', key: string, value: string) => {
      let element = document.head.querySelector<HTMLMetaElement>(selector);
      if (!element) { element = create(); element.setAttribute(attr, key); document.head.appendChild(element); }
      element.setAttribute('content', value);
    };
    const meta = () => document.createElement('meta');
    setMeta('meta[name="description"]', meta, 'name', 'description', description);
    setMeta('meta[property="og:title"]', meta, 'property', 'og:title', title);
    setMeta('meta[property="og:description"]', meta, 'property', 'og:description', description);
    setMeta('meta[property="og:url"]', meta, 'property', 'og:url', window.location.href);
    setMeta('meta[property="og:type"]', meta, 'property', 'og:type', page === 'detail' ? 'article' : 'website');
    setMeta('meta[name="twitter:title"]', meta, 'name', 'twitter:title', title);
    setMeta('meta[name="twitter:description"]', meta, 'name', 'twitter:description', description);
    // Private sections stay out of the index; public ones are explicitly welcome.
    // The server-rendered pages arrive with "index, follow" in their head, so a
    // public SPA route must keep it instead of dropping the tag.
    const privatePage = page === 'admin' || page === 'seo' || page === 'favorites' || (page === 'profile' && profileId === 'me') || (page === 'profile' && !currentProfile);
    let robots = document.head.querySelector<HTMLMetaElement>('meta[name="robots"]');
    if (privatePage) {
      if (!robots) { const element = document.createElement('meta'); element.setAttribute('name', 'robots'); element.setAttribute('content', 'noindex, nofollow'); document.head.appendChild(element); }
      else robots.setAttribute('content', 'noindex, nofollow');
    } else {
      if (!robots) { robots = document.createElement('meta'); robots.setAttribute('name', 'robots'); document.head.appendChild(robots); }
      robots.setAttribute('content', 'index, follow, max-image-preview:large, max-snippet:-1');
    }
    const canonical = document.head.querySelector<HTMLLinkElement>('link[rel="canonical"]');
    if (!canonical) { const element = document.createElement('link'); element.rel = 'canonical'; document.head.appendChild(element); }
    // Server-rendered collections (/jokes, /rules, legal pages, home) keep the
    // canonical the server wrote: "/jokes" is a real document, not the home
    // page, and rewriting it would merge it into "/" for Google.
    const serverCollection = serverCanonicalPaths.has(window.location.pathname);
    const canonicalPath = serverCollection ? window.location.pathname : page === 'legal' ? `/${legalPage}` : clusterPage ? `/cluster/${clusterPage.slug}` : page === 'seo' ? '/seo' : page === 'home' ? '/' : window.location.pathname;
    document.head.querySelector<HTMLLinkElement>('link[rel="canonical"]')?.setAttribute('href', `${window.location.origin}${canonicalPath}`);
  }, [page, legalPage, submittedQuery, detailJoke, currentProfile, profileId, clusterFilters]);
  const detailJokeLoaded = detailJoke !== null;
  useEffect(() => {
    if (page !== 'detail') return;
    const frame = window.requestAnimationFrame(() => window.scrollTo({ top: 0, left: 0, behavior: 'instant' }));
    return () => window.cancelAnimationFrame(frame);
  }, [page, detailId]);
  useEffect(() => {
    if (page !== 'detail' || !detailId || !backendAvailable || detailJokeLoaded) return;
    const controller = new AbortController();
    fetch(`/api/jokes/${encodeURIComponent(detailId)}`, { signal: controller.signal })
      .then((response) => response.ok ? response.json() : null)
      .then((joke: Joke | null) => {
        if (!joke?.id) return;
        setAllJokes((current) => current.some((item) => item.id === joke.id) ? current : [...current, joke]);
      })
      .catch(() => undefined);
    return () => controller.abort();
  }, [page, detailId, backendAvailable, detailJokeLoaded]);
  useEffect(() => {
    if (!selectedJoke) return;
    const currentSelection = allJokes.find((joke) => joke.id === selectedJoke.id);
    if (currentSelection) {
      if (currentSelection !== selectedJoke) setSelectedJoke(currentSelection);
      return;
    }
    setSelectedJoke(allJokes[0] ?? null);
  }, [allJokes, selectedJoke]);
  const similarJokes = detailJoke ? visibleJokes.filter((item) => item.id !== detailJoke.id)
    .map((item) => ({ item, score: item.triggers.filter((tag) => detailJoke.triggers.includes(tag)).length + (item.cluster.slug === detailJoke.cluster.slug ? 1 : 0) }))
    .sort((a, b) => b.score - a.score).slice(0, 3).map(({ item }) => item) : [];

  const navItems = [
    { id: 'home', label: 'Галактика', icon: Home, path: '/' },
    { id: 'standup', label: 'Студия стендапа', icon: Sparkles, path: '/standup' },
    { id: 'favorites', label: 'Избранное', icon: Bookmark, path: '/favorites' },
    { id: 'profile', label: 'Мой профиль', icon: UserRound, path: '/user/me' },
  ];
  const legalBreadcrumbs: Record<LegalPageKind, string> = { payments: 'Тарифы и оплата', offer: 'Публичная оферта', requisites: 'Реквизиты', rules: 'Правила сообщества' };
  const currentBreadcrumb = page === 'legal' ? legalBreadcrumbs[legalPage]
    : page === 'seo' ? 'Проверка индексации'
    : page === 'home' ? 'Обзор'
      : page === 'standup' ? 'Студия стендапа'
        : page === 'favorites' ? 'Избранное'
          : page === 'profile' ? 'Профиль'
            : page === 'detail' ? 'Шутка' : 'Администрирование';

  return <div className="app-root">
    <div className="app-frame">
      <aside className={`sidebar ${showMobileMenu ? 'sidebar-open' : ''}`}>
        <button className="brand-lockup" onClick={() => navigate('/')} aria-label="На главную">
          <span className="brand-icon"><span /><i /><b /></span>
          <span className="brand-copy"><strong>jokegalaxy</strong><small>юмор на своей орбите</small></span>
        </button>
        <div className="sidebar-label">РАЗДЕЛЫ</div>
        <nav className="primary-nav" aria-label="Основная навигация">
          {navItems.map((item) => {
            const Icon = item.icon;
            const active = (item.id === 'home' && page === 'home') || page === item.id;
            return <button className={`nav-item ${active ? 'nav-item-active' : ''}`} key={item.id} onClick={() => navigate(item.path)}>
              <Icon size={18} strokeWidth={1.8} /><span>{item.label}</span>
            </button>;
          })}
        </nav>
        <div className="sidebar-separator" />
        <div className="sidebar-label sidebar-label-row"><span>ВАШИ КЛАСТЕРЫ</span></div>
        <div className="sidebar-clusters" role="group" aria-label="Кластеры">
          {clusters.map((cluster) => <button key={cluster.slug} className={`sidebar-cluster ${clusterFilters.length && clusterFilters.length < clusters.length && clusterFilters.includes(cluster.slug) ? 'sidebar-cluster-active' : ''}`} onClick={() => {
            setClusterFilters((current) => toggleClusterSlug(current, cluster.slug));
            setPage('home');
          }}><span className="cluster-dot" style={{ background: cluster.color }} />{cluster.name}</button>)}
        </div>
        <div className="sidebar-bottom">
          <button className="install-cta" onClick={handleInstall}><span className="install-star"><Sparkles size={14} /></span><span><b>С собой в телефоне</b><small>Установить приложение</small></span><ArrowUpRight size={15} /></button>
          {currentUser ? <button className="profile-mini" onClick={() => navigate('/user/me')}><Avatar user={currentUser} size="small" /><span><b>{currentUser.username}</b><small>Ваш профиль</small></span><ChevronRight size={14} /></button> : <button className="profile-mini" onClick={() => backendAvailable ? window.location.assign('/auth/yandex/login') : showToast('Вход станет доступен после подключения сервера.')}><span className="avatar avatar-small account-action-icon"><UserRound size={15} /></span><span><b>{backendAvailable ? 'Войти через Яндекс' : 'Нет подключения к серверу'}</b><small>Профиль появится после входа</small></span><ChevronRight size={14} /></button>}
          {currentUser?.role === 'admin' && <a className="admin-subtle-link" href="/admin" onClick={(event) => { event.preventDefault(); navigate('/admin'); }}><Shield size={13} /> Панель редакции</a>}
        </div>
      </aside>

      <main className="main-area">
        <header className="topbar">
          <button className="mobile-menu-button" onClick={() => setShowMobileMenu((value) => !value)} aria-label="Открыть меню">{showMobileMenu ? <X size={20} /> : <Menu size={20} />}</button>
          <div className="topbar-breadcrumb"><span>ГАЛАКТИКА ЮМОРА</span><ChevronRight size={13} /><span className="breadcrumb-current">{currentBreadcrumb}</span></div>
          <div className="topbar-actions">{currentUser && <button className="balance-pill" onClick={() => setShowCreditsModal(true)}><Zap size={14} fill="currentColor" />{credits}<span>генераций</span></button>}<button className="button button-primary button-top-add" onClick={() => setShowAddModal(true)}><Plus size={16} />Добавить шутку</button>{currentUser ? <button className="top-avatar" onClick={() => navigate('/user/me')} aria-label="Мой профиль"><Avatar user={currentUser} size="small" /></button> : <button className="button button-secondary button-login" disabled={!backendAvailable} onClick={() => window.location.assign('/auth/yandex/login')}>Войти</button>}</div>
        </header>

        <div className="content-wrap">
          {page === 'home' && <HomePage
            allJokes={visibleJokes} mapCollectionLoading={mapCollectionLoading} mapCollectionCount={mapCollectionCount} mapCollectionError={mapCollectionError} backendAvailable={backendAvailable} onRefreshMapCollection={() => setMapRefreshRequest((request) => request + 1)} onClearTags={clearTagFilters}
            filteredJokes={filteredJokes} popularTriggers={popularTriggers} visibleCount={visibleCount} setVisibleCount={setVisibleCount}
            selectedJoke={selectedJoke && (!selectedJoke.isAdult || allowAdultJokes) ? selectedJoke : visibleJokes[0] ?? null} setSelectedJoke={setSelectedJoke} hoveredJoke={hoveredJoke} setHoveredJoke={setHoveredJoke}
            searchText={searchText} setSearchText={setSearchText} searchInputRef={searchInputRef} submittedQuery={submittedQuery}
            searchMode={searchMode} setSearchMode={(mode) => { setSearchMode(mode); if (submittedQuery) void runSearch(submittedQuery, mode); else syncSearchInHistory('', mode); }}
            searchResponse={visibleSearchResponse} allSearchResultIds={allSearchResultIds} isSearching={isSearching} runSearch={runSearch}
            activeTriggers={activeTriggers} setActiveTriggers={setActiveTriggers} clusterFilters={clusterFilters} setClusterFilters={setClusterFilters}
            sortMode={sortMode} setSortMode={setSortMode} onlyMine={onlyMine} setOnlyMine={setOnlyMine}
            sentinelRef={sentinelRef}
            serverHasMore={serverHasMore} loadingMore={loadingMore} onLoadMore={loadMoreServer}
            onLike={toggleLike} onFavorite={toggleFavorite} onTag={openTagOrCluster} onProfile={openProfile} onOpen={openJoke} onShare={shareJoke} onCopy={copyJoke}
            onVoice={() => startVoice((value) => { setSearchText(value); searchInputRef.current?.focus(); })}
            onAdd={() => setShowAddModal(true)} onClear={() => { setSubmittedQuery(''); setSearchResponse(null); setSearchText(''); setActiveTriggers([]); setClusterFilters([]); window.history.pushState({}, '', pathWithSearch('/', '', searchMode)); }}
          />}
          {page === 'standup' && <StandupPage credits={credits} setCredits={setCredits} jokes={visibleJokes} showToast={showToast} backendAvailable={backendAvailable} authenticated={Boolean(currentUser)} onTopUp={() => setShowCreditsModal(true)} onVoice={(setter, current) => startVoice(setter, current)} />}
          {page === 'favorites' && <FavoritesPage jokes={filteredJokes} onLike={toggleLike} onFavorite={toggleFavorite} onTag={openTagOrCluster} onProfile={openProfile} onOpen={openJoke} onShare={shareJoke} onCopy={copyJoke} onExplore={() => navigate('/')} authRequired={backendAvailable && !currentUser} hasMore={serverHasMore} loadingMore={loadingMore} onLoadMore={loadMoreServer} />}
          {page === 'profile' && (currentProfile ? <ProfilePage user={currentProfile} isOwner={profileId === 'me' || profileId === currentUser?.id} authenticated={Boolean(currentUser)} onLogout={signOut} jokes={filteredJokes} allJokes={visibleJokes} onLike={toggleLike} onFavorite={toggleFavorite} onTag={openTagOrCluster} onProfile={openProfile} onOpen={openJoke} onShare={shareJoke} onCopy={copyJoke} onAdd={() => setShowAddModal(true)} onEdit={startEditJoke} onOpenStudio={() => navigate('/standup')} showToast={showToast} hasMore={serverHasMore} loadingMore={loadingMore} onLoadMore={loadMoreServer} /> : <ProfileUnavailable profileId={profileId} backendAvailable={backendAvailable} />)}
          {page === 'detail' && detailJoke ? <DetailPage joke={detailJoke} similar={similarJokes} onLike={toggleLike} onFavorite={toggleFavorite} onTag={openTagOrCluster} onProfile={openProfile} onOpen={openJoke} onShare={shareJoke} onCopy={copyJoke} onBack={() => navigate(lastHomeHrefRef.current)} onEdit={currentUser?.id === detailJoke.author.id ? startEditJoke : undefined} /> : page === 'detail' ? <section className="detail-page"><EmptyState title="Шутка не найдена" text="Возможно, ссылка устарела или публикация удалена." button="Вернуться в галактику" onClick={() => navigate('/')} /></section> : null}
          {page === 'admin' && (currentUser?.role === 'admin' ? <AdminConsole jokes={allJokes} setJokes={setAllJokes} onlineMode={backendAvailable} showToast={showToast} onRefreshTriggers={refreshPopularTriggers} onOpenRules={() => navigate('/rules')} /> : <section className="admin-page"><EmptyState title={authChecked ? 'Нет доступа' : 'Проверяем доступ'} text="Панель редакции доступна только пользователям с ролью администратора." /></section>)}
          {page === 'legal' && <LegalPages kind={legalPage} />}
          {page === 'seo' && <SeoStatusPage siteUrl={siteUrl} />}
        </div>
        <footer className="app-footer">
          <span>© 2026 Галактика юмора</span>
          <nav className="app-footer-legal-links" aria-label="Тарифы и юридическая информация">
            <a href="/payments">Тарифы и оплата</a>
            <a href="/offer">Оферта</a>
            <a href="/requisites">Реквизиты</a>
            <a href="/rules">Правила сообщества</a>
            <a href="/jokes">Все шутки</a>
            {currentUser?.role === 'admin' && <a href="/seo">Проверка индексации</a>}
          </nav>
          <span className="app-footer-meta">Собрано с <span className="footer-heart">♥</span> и самоиронией</span>
          <button onClick={() => { setOnboardingStep(0); setShowOnboarding(true); }}>Как это работает?</button>
        </footer>
      </main>
      {showMobileMenu && <button className="mobile-scrim" onClick={() => setShowMobileMenu(false)} aria-label="Закрыть меню" />}
    </div>

    {sharingJoke && <ShareJokeModal joke={sharingJoke} onClose={() => setSharingJoke(null)} onToast={showToast} />}
    {showOnboarding && <OnboardingModal step={onboardingStep} setStep={setOnboardingStep} onClose={finishOnboarding} />}
    {(showAddModal || editingJoke) && <AddJokeModal initialJoke={editingJoke ?? undefined} onOpenRules={() => { closeAddModal(); window.setTimeout(() => navigate('/rules'), 0); }} onClose={closeAddModal} onlineMode={backendAvailable} authRequired={!backendAvailable || !currentUser} onSave={(joke) => {
      if (editingJoke) {
        setAllJokes((current) => current.map((item) => item.id === joke.id ? joke : item));
        setSelectedJoke(joke);
        setSearchResponse(null);
        void refreshPopularTriggers();
        showToast('Изменения сохранены.');
      } else {
        setAllJokes((current) => [joke, ...current]);
        setSelectedJoke(joke);
        setVisibleCount((count) => count + 1);
        void refreshPopularTriggers();
        showToast('Шутка добавлена в Галактику. Спасибо!');
      }
      closeAddModal();
    }} onToast={showToast} />}
    {showCreditsModal && <CreditsModal onClose={() => setShowCreditsModal(false)} credits={credits} backendAvailable={backendAvailable} authenticated={Boolean(currentUser)} email={currentUser?.email ?? ''} onToast={showToast} />}
    {toastMessage && <Toast message={toastMessage} onClose={() => setToastMessage('')} />}
  </div>;
}

function HomePage(props: {
  allJokes: Joke[]; mapCollectionLoading: boolean; mapCollectionCount: number | null; mapCollectionError: string; backendAvailable: boolean;
  onRefreshMapCollection: () => void; onClearTags: () => void; filteredJokes: Joke[]; popularTriggers: string[];
  visibleCount: number; setVisibleCount: React.Dispatch<React.SetStateAction<number>>;
  selectedJoke: Joke | null; setSelectedJoke: (joke: Joke | null) => void; hoveredJoke: Joke | null; setHoveredJoke: (joke: Joke | null) => void;
  searchText: string; setSearchText: (value: string) => void; searchInputRef: React.RefObject<HTMLInputElement>; submittedQuery: string;
  searchMode: SearchMode; setSearchMode: (mode: SearchMode) => void; searchResponse: JokeSearchResponse | null; allSearchResultIds: Set<string>;
  isSearching: boolean; runSearch: (query?: string, mode?: SearchMode) => Promise<void>; activeTriggers: string[]; setActiveTriggers: React.Dispatch<React.SetStateAction<string[]>>; clusterFilters: string[];
  setClusterFilters: React.Dispatch<React.SetStateAction<string[]>>; sortMode: SortMode; setSortMode: (mode: SortMode) => void;
  onlyMine: boolean; setOnlyMine: (value: boolean) => void;
  sentinelRef: React.RefObject<HTMLDivElement>; serverHasMore: boolean; loadingMore: boolean; onLoadMore: () => Promise<void>;
  onLike: (id: string) => void; onFavorite: (id: string) => void; onTag: (tag: string) => void;
  onProfile: (id: string) => void; onOpen: (id: string) => void; onShare: (id: string) => void; onCopy: (id: string) => void; onVoice: () => void; onAdd: () => void;
  onClear: () => void;
}) {
  const {
    allJokes, mapCollectionLoading, mapCollectionCount, mapCollectionError, backendAvailable, onRefreshMapCollection, onClearTags,
    filteredJokes, popularTriggers, visibleCount, setVisibleCount, selectedJoke, setSelectedJoke, hoveredJoke, setHoveredJoke,
    searchText, setSearchText, searchInputRef, submittedQuery, searchMode, setSearchMode, searchResponse, allSearchResultIds,
    isSearching, runSearch, activeTriggers, setActiveTriggers, clusterFilters, setClusterFilters, sortMode, setSortMode, onlyMine, setOnlyMine,
    sentinelRef, serverHasMore, loadingMore, onLoadMore,
    onLike, onFavorite, onTag, onProfile, onOpen, onShare, onCopy, onVoice, onAdd, onClear,
  } = props;
  // Trigger pills are filters, exactly like cluster pills: toggle in place,
  // keep the URL shareable, never scroll the page.
  const toggleTrigger = (tag: string) => {
    const next = activeTriggers.some((trigger) => normalizeTrigger(trigger) === normalizeTrigger(tag))
      ? activeTriggers.filter((trigger) => normalizeTrigger(trigger) !== normalizeTrigger(tag))
      : [...activeTriggers, tag];
    setActiveTriggers(next);
    const url = new URL(window.location.href);
    url.searchParams.delete('tag');
    next.forEach((item) => url.searchParams.append('tag', item));
    window.history.replaceState({}, '', `${url.pathname}${url.search}${url.hash}`);
  };
  const searchSectionRef = useRef<HTMLElement>(null);
  // `scroll-margin-top` only covers the fixed header; make sure nested scroll
  // containers and older engines land exactly there as well.
  const scrollToSearch = () => {
    const section = searchSectionRef.current;
    if (!section) return;
    const header = document.querySelector<HTMLElement>('.topbar');
    const headerOffset = header ? header.getBoundingClientRect().height + 10 : 0;
    const top = section.getBoundingClientRect().top + window.scrollY - headerOffset;
    window.scrollTo({ top: Math.max(0, top), behavior: 'smooth' });
  };
  const galaxyJokes = useMemo(() => allJokes.filter((joke) =>
    (!clusterFilters.length || clusterFilters.includes(joke.cluster.slug)) && matchesSelectedTriggers(joke, activeTriggers),
  ), [allJokes, clusterFilters, activeTriggers]);
  const displayJokes = filteredJokes.slice(0, visibleCount);
  const keywordResults = (searchResponse?.keyword_results ?? []).filter((joke) => matchesSelectedTriggers(joke, activeTriggers));
  const semanticResults = (searchResponse?.semantic_results ?? []).filter((joke) => matchesSelectedTriggers(joke, activeTriggers));
  const allClustersSelected = clusterFilters.length === 0 || clusterFilters.length === clusters.length;
  const chooseRandomGalaxyJoke = () => {
    if (!galaxyJokes.length) return;
    const alternatives = galaxyJokes.length > 1
      ? galaxyJokes.filter((joke) => joke.id !== selectedJoke?.id)
      : galaxyJokes;
    setSelectedJoke(alternatives[Math.floor(Math.random() * alternatives.length)]);
  };
  const toggleClusterFilter = (slug: string) => {
    setClusterFilters((current) => toggleClusterSlug(current, slug));
  };
  useEffect(() => {
    const nextSelection = galaxyJokes[0] ?? null;
    if (selectedJoke && galaxyJokes.some((joke) => joke.id === selectedJoke.id)) return;
    if (selectedJoke?.id !== nextSelection?.id) setSelectedJoke(nextSelection);
  }, [galaxyJokes, selectedJoke, setSelectedJoke]);

  useEffect(() => {
    if (visibleCount >= filteredJokes.length && serverHasMore && !loadingMore) void onLoadMore();
  }, [visibleCount, filteredJokes.length, serverHasMore, loadingMore, onLoadMore]);

  return <>
    <section className="explore-grid">
      <div className="panel galaxy-panel">
        <div className="panel-heading galaxy-heading"><div><div className="panel-title-line"><span className="orbit-mark"><span /></span><h2>Карта юмора</h2></div><p>Цвет — кластер, точки — шутки в пространстве.</p></div></div>
        {mapCollectionError && <div className="map-collection-controls">
          <span className="map-collection-status map-collection-status-error" role="status" aria-live="polite"><Info size={13} /><span>{mapCollectionError}</span></span>
          <button type="button" className="button button-ghost button-small map-retry-button" onClick={onRefreshMapCollection} disabled={!backendAvailable || mapCollectionLoading}>{mapCollectionLoading ? <LoaderCircle size={13} className="spin" /> : <ArrowRight size={13} />}Повторить загрузку</button>
        </div>}
        <div className="galaxy-stage"><Suspense fallback={<div className="galaxy-loading">Загружаем трёхмерную карту…</div>}><Galaxy
          jokes={galaxyJokes}
          clusters={clusters}
          selectedClusterSlugs={allClustersSelected ? ALL_CLUSTER_SLUGS : clusterFilters}
          onToggleCluster={toggleClusterFilter}
          onClearClusterFilters={() => setClusterFilters([...ALL_CLUSTER_SLUGS])}
          selectedId={selectedJoke?.id}
          highlightedIds={submittedQuery ? allSearchResultIds : undefined}
          searchText={searchText}
          submittedQuery={submittedQuery}
          isSearching={isSearching}
          onSearchTextChange={setSearchText}
          onSearch={(query) => { void runSearch(query); }}
          onSelect={setSelectedJoke}
          onHover={setHoveredJoke}
          onLike={onLike}
          onFavorite={onFavorite}
          onCopy={onCopy}
          onShare={onShare}
          onOpen={onOpen}
          onScrollToSearch={scrollToSearch}
          onRandom={chooseRandomGalaxyJoke}
        /></Suspense>
          {hoveredJoke && <div className="galaxy-hover-card"><span className="cluster-dot" style={{ background: hoveredJoke.cluster.color }} /><span>{truncateJokePreview(hoveredJoke.text.replace(/\n/g, ' '))}</span>{hoveredJoke.isAdult && <span className="adult-badge" aria-label="Для взрослых, 18+">18+</span>}<ArrowUpRight size={14} /></div>}
          <div className="galaxy-stat"><span className="galaxy-stat-number">{galaxyJokes.length.toLocaleString('ru-RU')}</span><span>{mapCollectionLoading ? 'загружаем коллекцию…' : 'точек на карте'}</span></div>
        </div>
        {searchResponse && <div className="map-search-note"><span className="map-search-pulse" />{allSearchResultIds.size} шуток подсвечены по запросу «{submittedQuery}»</div>}
      </div>
    </section>

    <h1 className="home-heading">Найди свою <span>шутку.</span></h1>

    <section className="search-section" aria-label="Поиск шуток" ref={searchSectionRef}>
      <form className="search-box" onSubmit={(event) => { event.preventDefault(); void runSearch(); }}>
        <span className="search-leading"><Search size={19} /></span>
        <input ref={searchInputRef} value={searchText} onChange={(event) => setSearchText(event.target.value)} placeholder="Слово или тема" aria-label="Найти шутку" />
        {searchText && <button type="button" className="clear-search" onClick={() => { setSearchText(''); void runSearch(''); }} aria-label="Очистить поиск"><X size={16} /></button>}
        <button type="button" className="voice-button" onClick={onVoice} aria-label="Голосовой поиск"><Mic size={17} /><span>Голосом</span></button>
        <button className="search-submit" aria-label="Искать">{isSearching ? <LoaderCircle size={18} className="spin" /> : <ArrowRight size={18} />}</button>
      </form>
      <div className="search-control-row">
        <div className="mode-switch" role="tablist" aria-label="Режим поиска">
          {(['hybrid', 'text', 'semantic'] as SearchMode[]).map((mode) => <button key={mode} className={`mode-tab ${searchMode === mode ? 'mode-tab-active' : ''}`} role="tab" aria-selected={searchMode === mode} onClick={() => setSearchMode(mode)}>
            {mode === 'hybrid' && <Sparkles size={13} />}{mode === 'text' && <Search size={13} />}{mode === 'semantic' && <Compass size={13} />}{MODE_LABELS[mode]}
          </button>)}
        </div>
      </div>
      <p className="search-mode-caption"><span aria-live="polite">{SEARCH_MODE_DESCRIPTIONS[searchMode]}</span></p>
    </section>

    {submittedQuery && <section className="search-results-section" aria-live="polite">
      <div className="results-heading"><div><span className="section-kicker">РЕЗУЛЬТАТЫ ПОИСКА</span><h2>Для запроса <span className="query-highlight">«{submittedQuery}»</span></h2></div><button className="clear-results" onClick={onClear}><X size={14} /> Очистить поиск</button></div>
      <div className="results-meta"><span className="result-mode-pill"><Sparkles size={12} />{MODE_LABELS[searchMode]}</span><span>{(keywordResults.length + semanticResults.length).toLocaleString('ru-RU')} совпадений</span><span className="result-live-dot" />{isSearching ? 'Ищем в галактике…' : 'Релевантность учтена'}</div>
      {searchResponse?.semantic_fallback && <div className="no-results-note"><Info size={15} />Смысловой сервис недоступен или часть векторов ещё не заполнена; выдача дополнена совпадениями по тексту и тегам.</div>}
      {!keywordResults.length && !semanticResults.length && !isSearching && <div className="no-results-note"><Info size={15} />{activeTriggers.length ? 'По выбранным тегам совпадений пока нет. Попробуйте снять часть фильтров или изменить запрос.' : allJokes.length ? 'Точных совпадений пока нет. Попробуйте изменить запрос.' : 'Коллекция пока пуста — добавьте первую шутку.'}</div>}
      {keywordResults.length > 0 && <div className="result-group"><div className="result-group-title"><span className="result-index">01</span><div><h3>Совпадения по словам</h3><p>Текст шутки и смысловые триггеры</p></div><span className="result-count">{keywordResults.length}</span></div><div className="result-card-grid">{keywordResults.slice(0, 4).map((joke) => <div key={joke.id} className="result-card-wrap"><div className="relevance-badge">{Math.round((joke.relevance ?? 0.82) * 100)}% в тему</div><JokeCard joke={joke} compact onLike={onLike} onFavorite={onFavorite} onTag={onTag} onProfile={onProfile} onOpen={onOpen} onShare={onShare} onCopy={onCopy} /></div>)}</div></div>}
      {semanticResults.length > 0 && <div className="result-group semantic-group"><div className="result-group-title"><span className="result-index semantic-index">{searchMode === 'semantic' ? '01' : '02'}</span><div><h3>{searchResponse?.semantic_fallback ? 'Смысловой поиск с подстраховкой' : searchMode === 'semantic' ? 'По смыслу и ситуации' : 'Похожие по смыслу'}</h3><p>{searchResponse?.semantic_fallback ? 'Где вектор недоступен, помогают текст и теги' : 'Нашли даже без общих слов'}</p></div><span className="result-count">{semanticResults.length}</span></div><div className="result-card-grid">{semanticResults.slice(0, 4).map((joke) => <div key={joke.id} className="result-card-wrap"><div className="relevance-badge semantic-relevance">{Math.round((joke.relevance ?? 0.76) * 100)}% близко</div><JokeCard joke={joke} compact onLike={onLike} onFavorite={onFavorite} onTag={onTag} onProfile={onProfile} onOpen={onOpen} onShare={onShare} onCopy={onCopy} /></div>)}</div></div>}
      {isSearching && <div className="search-loading"><LoaderCircle size={16} className="spin" /> Подбираем смысловые совпадения…</div>}
    </section>}

    <div className="filter-title-row" id="clusters-block">
      <span className="filter-title">Кластеры</span>
      {!allClustersSelected && <button type="button" className="clear-tags-button" onClick={() => setClusterFilters([...ALL_CLUSTER_SLUGS])}>Показать все</button>}
    </div>
    <div className="toggle-tags-row" role="group" aria-label="Фильтр по кластерам">
      <div className="toggle-tags">
        {clusters.map((cluster) => {
          const selected = allClustersSelected || clusterFilters.includes(cluster.slug);
          return <button
            key={cluster.slug}
            type="button"
            className={`toggle-tag cluster-tag-pill ${selected ? 'toggle-tag-active' : ''}`}
            onClick={() => toggleClusterFilter(cluster.slug)}
            aria-pressed={selected}
            title={cluster.name}
            aria-label={`${selected ? 'Убрать кластер из фильтра' : 'Добавить кластер в фильтр'}: ${cluster.name}`}
          ><span className="cluster-dot" style={{ background: cluster.color }} aria-hidden="true" />{shortClusterName(cluster.slug, cluster.name)}</button>;
        })}
      </div>
    </div>

    {(popularTriggers.length > 0 || activeTriggers.length > 0) && <>
      <div className="filter-title-row" id="triggers-block">
        <span className="filter-title">Триггеры</span>
        {activeTriggers.length > 0 && <button type="button" className="clear-tags-button" onClick={onClearTags} aria-label={`Сбросить выбранные теги: ${activeTriggers.length}`}><X size={13} />Сбросить</button>}
      </div>
      <div className="toggle-tags-row">
        <div className="toggle-tags">{popularTriggers.map((tag, index) => {
          const selected = activeTriggers.some((trigger) => normalizeTrigger(trigger) === normalizeTrigger(tag));
          return <button key={tag} type="button" aria-pressed={selected} className={`toggle-tag ${selected ? 'toggle-tag-active' : ''}`} onClick={() => toggleTrigger(tag)}><span className={`popular-dot pop-dot-${index % 4}`} />{tag}{selected && <X size={11} />}</button>;
        })}</div>
      </div>
    </>}

    <div className="filter-panel">
      <div className="filter-left">
        <button type="button" className={`filter-switch ${onlyMine ? 'filter-switch-on' : ''}`} role="switch" aria-checked={onlyMine} onClick={() => setOnlyMine(!onlyMine)}><span>Мои</span><span className="filter-switch-track" aria-hidden="true"><span /></span></button>
      </div>
      <label className="sort-select"><span>Сортировка</span><select value={sortMode} onChange={(event) => setSortMode(event.target.value as SortMode)} aria-label="Сортировка шуток">{Object.entries(SORT_LABELS).map(([key, label]) => <option key={key} value={key}>{label}</option>)}</select><ChevronDown size={13} /></label>
    </div>

    <section className="feed-section">
      <div className="feed-heading"><div><span className="section-kicker">ИЗ ВСЕХ ОРБИТ</span><h2>{activeTriggers.length === 1 ? `Шутки по тегу «${activeTriggers[0]}»` : activeTriggers.length > 1 ? `Шутки по тегам «${activeTriggers.join('», «')}»` : !allClustersSelected ? 'Выбранные кластеры' : 'Свежие шутки'} <span className="feed-count">{filteredJokes.length}</span></h2></div><button className="button button-ghost" onClick={onAdd}><Plus size={15} />Поделиться своей</button></div>
      {!displayJokes.length ? allJokes.length === 0 ? <EmptyState title="Галактика ждёт первую шутку" text="После публикации она появится в ленте и на карте." button="Добавить шутку" onClick={onAdd} /> : <EmptyState title="На этой орбите пока тихо" text="Попробуйте другую тему или сортировку." button="Сбросить фильтры" onClick={onClear} /> : <div className="feed-grid">{displayJokes.map((joke) => <JokeCard key={joke.id} joke={joke} onLike={onLike} onFavorite={onFavorite} onTag={onTag} onProfile={onProfile} onOpen={onOpen} onShare={onShare} onCopy={onCopy} />)}</div>}
      {visibleCount < filteredJokes.length && <div ref={sentinelRef} className="feed-sentinel"><span className="loading-orbit" /><span>Подтягиваем шутки из другой орбиты…</span><button onClick={() => setVisibleCount((count) => Math.min(count + 8, filteredJokes.length))}>Показать ещё</button></div>}
      {visibleCount >= filteredJokes.length && serverHasMore && <div ref={sentinelRef} className="feed-sentinel"><span className="loading-orbit" /><span>{loadingMore ? 'Загружаем следующую партию…' : 'Здесь есть ещё шутки, подгружаем.'}</span><button onClick={() => void onLoadMore()}>Загрузить ещё</button></div>}
      {visibleCount >= filteredJokes.length && !serverHasMore && filteredJokes.length > 8 && <div className="feed-end"><span>✦</span> Вы на краю этой орбиты. Пока что.</div>}
    </section>
  </>;
}

function StandupPage({ credits, setCredits, jokes, showToast, backendAvailable, authenticated, onTopUp, onVoice }: {
  credits: number; setCredits: React.Dispatch<React.SetStateAction<number>>; jokes: Joke[]; showToast: (message: string) => void;
  backendAvailable: boolean; authenticated: boolean; onTopUp: () => void; onVoice: (setter: (value: string) => void, current?: string) => void;
}) {
  const [story, setStory] = useState('');
  const [style, setStyle] = useState<string>('custom');
  const [themes, setThemes] = useState<string[]>([]);
  const [candidates, setCandidates] = useState<Joke[]>([]);
  const [selectedIds, setSelectedIds] = useState<string[]>([]);
  const [generated, setGenerated] = useState('');
  const [savedGenerated, setSavedGenerated] = useState('');
  const [activeScriptId, setActiveScriptId] = useState<string | null>(null);
  const [isSavingGenerated, setIsSavingGenerated] = useState(false);
  const [draftSaveState, setDraftSaveState] = useState<'idle' | 'saving' | 'saved' | 'error'>('idle');
  const [draftReady, setDraftReady] = useState(false);
  const [isSuggesting, setIsSuggesting] = useState(false);
  const [isGenerating, setIsGenerating] = useState(false);
  const [hasGenerated, setHasGenerated] = useState(false);
  const storyRef = useRef<HTMLTextAreaElement>(null);
  const currentDraftIdRef = useRef<string | null>(null);
  const savedDraftSignatureRef = useRef('');
  const draftSaveQueueRef = useRef<Promise<void>>(Promise.resolve());

  const makeDraftSignature = (storyValue: string, styleValue: string, jokeIDs: string[]) => JSON.stringify([
    storyValue.trim(), styleValue, [...jokeIDs].sort(),
  ]);

  const persistDraft = useCallback((storyValue: string, styleValue: string, jokeIDs: string[]) => {
    const normalizedStory = storyValue.trim();
    if (!backendAvailable || !authenticated || !normalizedStory) return Promise.resolve<string | null>(null);
    const signature = makeDraftSignature(normalizedStory, styleValue, jokeIDs);
    let resultID: string | null = null;
    const operation = draftSaveQueueRef.current.then(async () => {
      if (signature === savedDraftSignatureRef.current && currentDraftIdRef.current) {
        resultID = currentDraftIdRef.current;
        return;
      }
      setDraftSaveState('saving');
      try {
        const saved = await saveStandupDraft({ story: normalizedStory, style: styleValue, jokeIds: jokeIDs });
        resultID = String(saved.id);
        currentDraftIdRef.current = resultID;
        savedDraftSignatureRef.current = signature;
        setDraftSaveState('saved');
      } catch (error) {
        setDraftSaveState('error');
        throw error;
      }
    });
    draftSaveQueueRef.current = operation.then(() => undefined, () => undefined);
    return operation.then(() => resultID);
  }, [authenticated, backendAvailable]);

  useEffect(() => {
    if (!backendAvailable || !authenticated) {
      setDraftReady(true);
      return;
    }
    let active = true;
    setDraftReady(false);
    loadStandupDraft().then((draft) => {
      if (!active || !draft) return;
      currentDraftIdRef.current = String(draft.id);
      savedDraftSignatureRef.current = makeDraftSignature(draft.story, draft.style || 'custom', draft.joke_ids ?? []);
      setStory(draft.story);
      setStyle(draft.style || 'custom');
      setSelectedIds((draft.joke_ids ?? []).map(String));
      setDraftSaveState('saved');
    }).catch(() => {
      if (active) setDraftSaveState('error');
    }).finally(() => {
      if (active) setDraftReady(true);
    });
    return () => { active = false; };
  }, [authenticated, backendAvailable]);

  useEffect(() => {
    if (!backendAvailable || !authenticated || !draftReady || isGenerating || !story.trim()) return;
    if (makeDraftSignature(story, style, selectedIds) === savedDraftSignatureRef.current) return;
    const timer = window.setTimeout(() => {
      void persistDraft(story, style, selectedIds).catch(() => undefined);
    }, 800);
    return () => window.clearTimeout(timer);
  }, [story, style, selectedIds, backendAvailable, authenticated, draftReady, isGenerating, persistDraft]);

  const handleSuggest = async () => {
    if (!backendAvailable) { showToast('Подбор шуток доступен после подключения сервера.'); return; }
    if (!authenticated) { showToast('Войдите через Яндекс ID, чтобы подобрать шутки к своей истории.'); return; }
    if (story.trim().length < 12) { showToast('Добавьте чуть больше деталей — так подберём шутки точнее.'); storyRef.current?.focus(); return; }
    setIsSuggesting(true);
    try {
      await persistDraft(story, style, selectedIds);
      const response = await suggestJokes(story);
      setThemes(response.themes ?? []);
      setCandidates(response.jokes ?? []);
      setSelectedIds((response.jokes ?? []).slice(0, 3).map((joke) => joke.id));
      if (!response.jokes?.length) showToast('В коллекции пока нет подходящих публикаций. Добавьте первую шутку.');
    } catch (error) {
      showToast(error instanceof Error ? error.message : 'Не удалось подобрать шутки.');
    } finally { setIsSuggesting(false); }
  };

  const syncCredits = async () => {
    if (!backendAvailable) return;
    try {
      const response = await fetch('/api/me');
      if (!response.ok) return;
      const payload = await response.json();
      if (payload?.authenticated) setCredits(Math.max(0, Number(payload.user?.standup_credits ?? 0)));
    } catch { /* Keep the optimistic balance until the API is reachable again. */ }
  };

  const saveGeneratedEdits = async (): Promise<boolean> => {
    if (generated === savedGenerated) return true;
    if (!activeScriptId) { showToast('Не удалось найти монолог в истории для сохранения.'); return false; }
    const text = generated.trim();
    if (!text || [...text].length > 20000) { showToast('Текст должен содержать от 1 до 20000 символов.'); return false; }
    setIsSavingGenerated(true);
    try {
      await updateStandupScript(activeScriptId, text);
      setGenerated(text);
      setSavedGenerated(text);
      showToast('Правки монолога сохранены.');
      return true;
    } catch (error) {
      showToast(error instanceof Error ? error.message : 'Не удалось сохранить правки.');
      return false;
    } finally { setIsSavingGenerated(false); }
  };

  const handleGenerate = async () => {
    if (!backendAvailable) { showToast('Генерация доступна после подключения сервера.'); return; }
    if (!authenticated) { showToast('Войдите через Яндекс ID, чтобы сохранить монолог и списать генерацию.'); return; }
    if (story.trim().length < 12) { showToast('Сначала расскажите свою историю.'); storyRef.current?.focus(); return; }
    if (credits < 1) {
      try { await persistDraft(story, style, selectedIds); }
      catch { showToast('Не удалось сохранить историю. Проверьте подключение и попробуйте снова.'); return; }
      onTopUp();
      return;
    }
    if (hasGenerated && generated !== savedGenerated && !(await saveGeneratedEdits())) return;

    setIsGenerating(true);
    let generationScriptID = '';
    let received = '';
    try {
      generationScriptID = await persistDraft(story, style, selectedIds) ?? '';
      if (!generationScriptID) throw new Error('Не удалось сохранить историю перед генерацией.');
      setCredits((value) => value - 1);
      setGenerated(''); setSavedGenerated(''); setHasGenerated(false); setActiveScriptId(null);
      const response = await fetch('/api/standup/generate', {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ story, style, joke_ids: selectedIds, script_id: generationScriptID }),
      });
      if (!response.ok) {
        const payload = await response.json().catch(() => null);
        setIsGenerating(false);
        if (response.status === 402) {
          setCredits(0);
          showToast(payload?.error ?? 'На балансе нет генераций.');
          onTopUp();
        } else {
          setCredits((value) => value + 1);
          showToast(payload?.error ?? 'Не удалось создать монолог. Генерация возвращена на баланс.');
        }
        return;
      }
      if (!response.body) throw new Error('Сервер не вернул поток генерации.');
      const reader = response.body.getReader();
      const decoder = new TextDecoder();
      let buffer = '';
      while (true) {
        const { done, value } = await reader.read();
        if (done) break;
        buffer += decoder.decode(value, { stream: true });
        const events = buffer.split('\n\n');
        buffer = events.pop() ?? '';
        for (const event of events) {
          const data = event.split('\n').find((line) => line.startsWith('data:'))?.slice(5).trim();
          if (!data || data === '[DONE]') continue;
          try {
            const payload = JSON.parse(data);
            const chunk = payload.text ?? payload.delta ?? '';
            if (chunk) { received += chunk; setGenerated((text) => text + chunk); }
          } catch { received += data; setGenerated((text) => text + data); }
        }
      }
    } catch (error) {
      setIsGenerating(false);
      await syncCredits();
      if (received) {
        setHasGenerated(true); setSavedGenerated(received); setActiveScriptId(generationScriptID);
        currentDraftIdRef.current = null;
        showToast('Поток прервался. Получившаяся часть сохранена в истории.');
      } else {
        showToast(error instanceof Error ? error.message : 'Не удалось связаться с сервером генерации.');
      }
      return;
    }
    if (!received) {
      setIsGenerating(false);
      await syncCredits();
      showToast('Сервер не вернул текст монолога. Черновик сохранён, баланс обновлён.');
      return;
    }
    await syncCredits();
    setIsGenerating(false); setHasGenerated(true); setSavedGenerated(received); setActiveScriptId(generationScriptID);
    currentDraftIdRef.current = null;
    showToast('Монолог готов и сохранён в истории. Хорошего выступления!');
  };

  const toggleCandidate = (id: string) => setSelectedIds((current) => current.includes(id) ? current.filter((item) => item !== id) : [...current, id]);
  const copyMonologue = async () => {
    try { await navigator.clipboard.writeText(generated); showToast('Монолог скопирован в буфер обмена.'); }
    catch { showToast('Не получилось скопировать текст.'); }
  };

  return <section className="standup-page">
    <div className="studio-hero"><div className="studio-orbit-art"><span className="studio-orbit orbit-a" /><span className="studio-orbit orbit-b" /><span className="studio-orbit-core"><Sparkles size={21} /></span><i className="studio-star star-a" /><i className="studio-star star-b" /></div><div className="studio-hero-copy"><div className="eyebrow"><span className="eyebrow-line" /> ТВОРЧЕСКАЯ СТУДИЯ</div><h1>Ваша история.<br /><span>Ваш выход.</span></h1><p>Превратите неловкий случай, маленькую победу или поездку в лифте в монолог, который хочется рассказать.</p><div className="studio-hero-tags"><span><Sparkles size={13} />Подбор шуток по смыслу</span><span><Zap size={13} />Потоковая генерация</span></div></div><div className="studio-credit-card"><div className="credit-card-top"><span className="credit-card-icon"><Zap size={16} fill="currentColor" /></span><span>ВАШ БАЛАНС</span><button onClick={onTopUp} aria-label="Пополнить баланс"><Plus size={15} /></button></div><div className="credit-big-number">{credits}<small>генераций</small></div><div className="credit-progress"><span style={{ width: `${Math.min(100, credits * 2)}%` }} /></div><button className="credit-topup-link" onClick={onTopUp}>Пополнить баланс <ArrowRight size={14} /></button></div></div>

    <div className="studio-workspace">
      <div className="studio-main-column">
        <section className="panel story-panel">
          <div className="panel-heading"><div><div className="step-kicker"><span>01</span> ВАША ИСТОРИЯ</div><h2>С чего всё началось?</h2><p>Напишите как другу — редактор поможет найти смешное.</p></div><span className="optional-label">ЛИЧНОЕ ОСТАЁТСЯ ЛИЧНЫМ</span></div>
          <div className="story-input-wrap"><textarea ref={storyRef} value={story} onChange={(event) => setStory(event.target.value)} onBlur={() => { void persistDraft(story, style, selectedIds).catch(() => undefined); }} placeholder="Что произошло? Чем вас зацепило?" maxLength={3500} /><button className="story-voice" onClick={() => onVoice((value) => setStory((current) => current ? `${current} ${value}` : value))}><Mic size={15} />Диктовать</button><span className="character-count">{story.length} / 3500</span></div>
          <div className="story-actions"><span><LockKeyhole size={13} />{authenticated ? 'История видна только вам' : 'Войдите, чтобы сохранять историю'}</span>{authenticated && <span className={`draft-save-status draft-save-${draftSaveState}`}>{draftSaveState === 'saving' ? <><LoaderCircle size={12} className="spin" />Сохраняем…</> : draftSaveState === 'saved' ? <><Check size={12} />Черновик сохранён</> : draftSaveState === 'error' ? 'Не удалось сохранить' : 'Автосохранение'}</span>}<button className="button button-secondary" disabled={isSuggesting || story.trim().length < 12} onClick={() => void handleSuggest()}>{isSuggesting ? <LoaderCircle size={15} className="spin" /> : <Wand2 size={15} />}{isSuggesting ? 'Ищем темы…' : 'Подобрать шутки в тему'}<ArrowRight size={14} /></button></div>
        </section>

        <section className="panel matches-panel">
          <div className="panel-heading match-heading"><div><div className="step-kicker"><span>02</span> МАТЕРИАЛ</div><h2>Добавим точные попадания</h2><p>Выберите шутки, которые хотите вплести в выступление.</p></div><span className="selection-counter">{selectedIds.length} выбрано</span></div>
          {themes.length > 0 && <div className="theme-strip"><span>Ваша история про</span>{themes.map((theme) => <span className="theme-chip" key={theme}>{theme}</span>)}</div>}
          {candidates.length ? <div className="candidate-list">{candidates.map((joke) => <label key={joke.id} className={`candidate-row ${selectedIds.includes(joke.id) ? 'candidate-row-selected' : ''}`}><input type="checkbox" checked={selectedIds.includes(joke.id)} onChange={() => toggleCandidate(joke.id)} /><span className="custom-checkbox"><Check size={12} /></span><span className="candidate-copy"><span>{truncateJokePreview(joke.text.replace(/\n/g, ' '))}</span><small><i style={{ background: joke.cluster.color }} />{joke.cluster.name}{joke.isAdult && <span className="adult-badge" aria-label="Для взрослых, 18+">18+</span>}</small></span><span className="candidate-likes"><Heart size={12} />{joke.likesCount}</span></label>)}</div> : <div className="matches-empty"><span className="matches-empty-icon"><Compass size={19} /></span><div><b>Пока нет подобранных шуток</b><span>Расскажите историю выше — найдём общие темы.</span></div></div>}
          <button className="browse-more-jokes" onClick={() => { const local = rankLocally(story || 'повседневность', jokes, 'semantic').semantic.slice(0, 3); setCandidates((current) => [...current, ...local.filter((item) => !current.some((old) => old.id === item.id))]); }}>Посмотреть ещё шутки <ArrowRight size={14} /></button>
        </section>
      </div>

      <aside className="studio-side-column">
        <section className="panel style-panel"><div className="panel-heading"><div><div className="step-kicker"><span>03</span> ПОДАЧА</div><h2>Выберите настроение</h2><p>Не копируйте — найдите свою интонацию.</p></div></div><div className="style-list">{STYLE_PRESETS.map((preset) => <button key={preset.id} className={`style-option ${style === preset.id ? 'style-option-active' : ''}`} onClick={() => setStyle(preset.id)}><span className="style-avatar" style={{ '--style-color': preset.color } as React.CSSProperties}>{preset.initials}</span><span className="style-option-copy"><b>{preset.title}</b><small>{preset.subtitle}</small></span><span className="style-radio"><i /></span></button>)}</div><div className="style-description"><Info size={13} /><span>{STYLE_PRESETS.find((preset) => preset.id === style)?.description}</span></div><button className="button button-primary generate-button" onClick={() => void handleGenerate()} disabled={isGenerating || story.trim().length < 12}><Sparkles size={16} />{isGenerating ? 'Собираем ваш монолог…' : 'Создать монолог'}<span className="generate-cost"><Zap size={12} />1</span></button><div className="generation-footnote">Одна генерация спишется с баланса</div></section>
        <section className={`panel output-panel ${generated ? 'output-panel-active' : ''}`}>
          <div className="output-heading"><div><span className="output-live"><i className={isGenerating ? 'output-dot-blink' : ''} />{isGenerating ? 'ПИШЕМ В РЕАЛЬНОМ ВРЕМЕНИ' : hasGenerated ? 'ВАШ МОНОЛОГ' : 'РЕЗУЛЬТАТ ПОЯВИТСЯ ЗДЕСЬ'}</span><h2>{hasGenerated ? 'Проверьте материал' : 'Сцена свободна'}</h2></div>{generated && !isGenerating && <div className="output-heading-actions"><StandupSpeechPlayer text={generated} /><button className="button button-secondary button-small output-copy-button" onClick={() => void copyMonologue()}><Copy size={14} />Скопировать</button></div>}</div>
          {generated ? hasGenerated && !isGenerating ? <textarea className="monologue-output monologue-editor" value={generated} onChange={(event) => setGenerated(event.target.value)} maxLength={20000} aria-label="Редактировать сгенерированный монолог" /> : <div className="monologue-output">{generated}{isGenerating && <span className="typing-cursor">▍</span>}</div> : <div className="output-placeholder"><span className="output-placeholder-mark">“</span><p>Сначала история. Потом — хорошие шутки.<br />А пока здесь чистый лист.</p><div className="stage-lights"><i /><i /><i /></div></div>}
          {hasGenerated && <div className="output-actions"><button className="button button-secondary button-small" onClick={() => void handleGenerate()} disabled={isGenerating || isSavingGenerated}><Sparkles size={14} />Ещё вариант · 1 генерация</button><div className="output-edit-actions">{generated !== savedGenerated ? <button className="button button-primary button-small" onClick={() => void saveGeneratedEdits()} disabled={isSavingGenerated}>{isSavingGenerated ? <LoaderCircle size={13} className="spin" /> : <Check size={13} />}{isSavingGenerated ? 'Сохраняем…' : 'Сохранить правки'}</button> : <span><Check size={13} />Изменения сохранены</span>}<span className="output-edit-note">Можно доработать вручную · до 20 000 символов</span></div></div>}
        </section>
      </aside>
    </div>
    <div className="studio-bottom-note"><Sparkles size={14} /><span>Хороший материал начинается с правды. Даже если она слегка преувеличена.</span><button onClick={() => onTopUp()}>Тарифы и генерации <ArrowRight size={13} /></button></div>
  </section>;
}

function FavoritesPage({ jokes, onLike, onFavorite, onTag, onProfile, onOpen, onShare, onCopy, onExplore, authRequired, hasMore, loadingMore, onLoadMore }: {
  jokes: Joke[]; onLike: (id: string) => void; onFavorite: (id: string) => void; onTag: (tag: string) => void;
  onProfile: (id: string) => void; onOpen: (id: string) => void; onShare: (id: string) => void; onCopy: (id: string) => void; onExplore: () => void;
  authRequired: boolean; hasMore: boolean; loadingMore: boolean; onLoadMore: () => Promise<void>;
}) {
  return <section className="collection-page"><div className="page-intro collection-intro"><div className="eyebrow"><span className="eyebrow-line" /> ВАША ЛИЧНАЯ ПОДБОРКА</div><div className="collection-title-row"><div><h1>Избранное<span className="title-star">✦</span></h1><p>Шутки, к которым хочется вернуться.</p></div><div className="collection-count"><Bookmark size={18} /><b>{jokes.length}</b><span>сохранено</span></div></div></div>{jokes.length ? <div className="feed-grid">{jokes.map((joke) => <JokeCard key={joke.id} joke={joke} onLike={onLike} onFavorite={onFavorite} onTag={onTag} onProfile={onProfile} onOpen={onOpen} onShare={onShare} onCopy={onCopy} />)}</div> : authRequired ? <div className="empty-state"><span className="empty-icon"><LockKeyhole size={20} /></span><h3>Войдите, чтобы увидеть избранное</h3><p>Сохранённые шутки привязаны к вашему аккаунту.</p><a className="button button-secondary button-small" href="/auth/yandex/login">Войти через Яндекс <ArrowRight size={14} /></a></div> : <EmptyState title="Здесь будет ваше смешное" text="Нажмите на закладку у понравившейся шутки — и она сохранится в этой подборке." button="Исследовать галактику" onClick={onExplore} />}{hasMore && <div className="feed-sentinel"><span>{loadingMore ? 'Загружаем сохранённые шутки…' : 'В коллекции есть ещё шутки.'}</span><button disabled={loadingMore} onClick={() => void onLoadMore()}>{loadingMore ? 'Загружаем…' : 'Показать ещё'}</button></div>}</section>;
}

function ProfileUnavailable({ profileId, backendAvailable }: { profileId: string; backendAvailable: boolean }) {
  const isOwnProfile = profileId === 'me';
  return <section className="profile-page"><div className="empty-state"><span className="empty-icon">{isOwnProfile ? <LockKeyhole size={20} /> : <UserRound size={20} />}</span><h3>{isOwnProfile ? backendAvailable ? 'Войдите, чтобы открыть профиль' : 'Профиль временно недоступен' : 'Профиль не найден'}</h3><p>{isOwnProfile ? backendAvailable ? 'После входа здесь появятся ваши публикации и сохранённые шутки.' : 'Подключите сервер, чтобы загрузить профиль.' : 'Публичный профиль появится здесь после первой публикации.'}</p>{isOwnProfile && backendAvailable && <a className="button button-secondary button-small" href="/auth/yandex/login">Войти через Яндекс <ArrowRight size={14} /></a>}</div></section>;
}

function ProfilePage({ user, isOwner, authenticated, onLogout, jokes, allJokes, onLike, onFavorite, onTag, onProfile, onOpen, onShare, onCopy, onAdd, onEdit, onOpenStudio, showToast, hasMore, loadingMore, onLoadMore }: {
  user: Author; isOwner: boolean; authenticated: boolean; onLogout: () => void; jokes: Joke[]; allJokes: Joke[]; onLike: (id: string) => void; onFavorite: (id: string) => void;
  onTag: (tag: string) => void; onProfile: (id: string) => void; onOpen: (id: string) => void; onShare: (id: string) => void; onCopy: (id: string) => void; onAdd: () => void; onEdit?: (joke: Joke) => void;
  onOpenStudio: () => void; showToast: (message: string) => void; hasMore: boolean; loadingMore: boolean; onLoadMore: () => Promise<void>;
}) {
  const [tab, setTab] = useState<'posts' | 'favorites' | 'standups'>('posts');
  const [standupScripts, setStandupScripts] = useState<StandupScript[]>([]);
  const [standupPage, setStandupPage] = useState(1);
  const [standupHasMore, setStandupHasMore] = useState(false);
  const [loadingStandups, setLoadingStandups] = useState(false);
  const [standupError, setStandupError] = useState('');
  const [editingScriptId, setEditingScriptId] = useState<string | null>(null);
  const [editingScriptText, setEditingScriptText] = useState('');
  const [savingScriptId, setSavingScriptId] = useState<string | null>(null);
  const profileJokes = isOwner ? allJokes.filter((joke) => joke.author.id === user.id) : jokes;
  useEffect(() => {
    setTab('posts');
    setEditingScriptId(null);
    setEditingScriptText('');
  }, [user.id]);
  useEffect(() => {
    if (isOwner && authenticated) return;
    setStandupScripts([]);
    setStandupHasMore(false);
    setStandupPage(1);
    setEditingScriptId(null);
    setEditingScriptText('');
  }, [isOwner, authenticated]);
  useEffect(() => {
    if (tab !== 'standups' || !isOwner || !authenticated) return;
    let active = true;
    setLoadingStandups(true);
    setStandupError('');
    loadStandupHistory(1).then((result) => {
      if (!active) return;
      setStandupScripts(result.scripts);
      setStandupHasMore(result.hasMore);
      setStandupPage(1);
    }).catch((error) => {
      if (active) setStandupError(error instanceof Error ? error.message : 'Не удалось загрузить историю стендапов.');
    }).finally(() => { if (active) setLoadingStandups(false); });
    return () => { active = false; };
  }, [tab, isOwner, authenticated, user.id]);
  const visible = tab === 'favorites' && isOwner ? allJokes.filter((joke) => joke.favorited) : profileJokes;
  const likes = user.totalLikes ?? profileJokes.reduce((sum, joke) => sum + joke.likesCount, 0);
  const jokeCount = user.jokesCount ?? profileJokes.length;
  const joined = user.createdAt ? `В Галактике с ${['января', 'февраля', 'марта', 'апреля', 'мая', 'июня', 'июля', 'августа', 'сентября', 'октября', 'ноября', 'декабря'][new Date(user.createdAt).getMonth()]} ${new Date(user.createdAt).getFullYear()}` : 'Дата регистрации не указана';
  const shareProfile = async () => {
    try { await navigator.clipboard.writeText(`${window.location.origin}/user/${encodeURIComponent(user.id)}`); }
    catch { /* sharing from Web Share API below */ }
  };
  const loadMoreStandups = async () => {
    if (loadingStandups || !standupHasMore) return;
    setLoadingStandups(true);
    setStandupError('');
    try {
      const nextPage = standupPage + 1;
      const result = await loadStandupHistory(nextPage);
      setStandupScripts((current) => [...current, ...result.scripts]);
      setStandupHasMore(result.hasMore);
      setStandupPage(nextPage);
    } catch (error) {
      setStandupError(error instanceof Error ? error.message : 'Не удалось загрузить историю стендапов.');
    } finally { setLoadingStandups(false); }
  };
  const copyStandup = async (text: string) => {
    try { await navigator.clipboard.writeText(text); showToast('Стендап скопирован в буфер обмена.'); }
    catch { showToast('Не получилось скопировать текст.'); }
  };
  const saveHistoryScript = async (id: string) => {
    const text = editingScriptText.trim();
    if (!text || [...text].length > 20000) { showToast('Текст должен содержать от 1 до 20000 символов.'); return; }
    setSavingScriptId(id);
    try {
      await updateStandupScript(id, text);
      setStandupScripts((current) => current.map((script) => script.id === id ? { ...script, generated_text: text, updated_at: new Date().toISOString() } : script));
      setEditingScriptId(null);
      setEditingScriptText('');
      showToast('Правки стендапа сохранены.');
    } catch (error) {
      showToast(error instanceof Error ? error.message : 'Не удалось сохранить правки.');
    } finally { setSavingScriptId(null); }
  };
  return <section className="profile-page"><div className="profile-cover"><span className="cover-orbit cover-orbit-a" /><span className="cover-orbit cover-orbit-b" /><span className="cover-glow" /><span className="cover-star cover-star-a">✦</span><span className="cover-star cover-star-b">✧</span><span className="cover-label">ПУБЛИЧНЫЙ ПРОФИЛЬ</span></div><div className="profile-identity"><div className="profile-avatar-wrap"><Avatar user={user} size="large" /></div><div className="profile-heading-copy"><div className="profile-name-row"><h1>{user.username}</h1>{isOwner && <span className="profile-owner-pill"><UserRound size={12} />Это вы</span>}</div><p>{user.bio || 'Описание не добавлено.'}</p><span className="profile-joined"><Clock3 size={13} />{joined}</span></div><div className="profile-actions"><button className="button button-secondary" onClick={() => { void shareProfile(); if (navigator.share) navigator.share({ title: `Профиль ${user.username}`, url: `${window.location.origin}/user/${user.id}` }).catch(() => undefined); }}><Share2 size={15} />Поделиться профилем</button>{isOwner && <>{authenticated ? <button type="button" className="profile-login-link" onClick={() => void onLogout()}>Выйти из аккаунта <ArrowUpRight size={12} /></button> : <a className="profile-login-link" href="/auth/yandex/login">Войти через Яндекс <ArrowUpRight size={12} /></a>}<button className="button button-primary" onClick={onAdd}><Plus size={15} />Новая шутка</button></>}</div></div><div className="profile-stats"><div><b>{jokeCount}</b><span>шуток</span></div><div><b>{likes.toLocaleString('ru-RU')}</b><span>лайков</span></div><div><b>{profileJokes.reduce((sum, joke) => sum + joke.favoritesCount, 0)}</b><span>сохранений</span></div></div><div className="profile-tabs">
    <button className={tab === 'posts' ? 'profile-tab-active' : ''} onClick={() => setTab('posts')}><FileText size={15} />Публикации <span>{jokeCount}</span></button>
    {isOwner && <button className={tab === 'favorites' ? 'profile-tab-active' : ''} onClick={() => setTab('favorites')}><Bookmark size={15} />Избранное <span>{allJokes.filter((joke) => joke.favorited).length}</span><LockKeyhole size={12} /></button>}
    {isOwner && <button className={tab === 'standups' ? 'profile-tab-active' : ''} onClick={() => setTab('standups')}><Sparkles size={15} />Мои стендапы <span>{standupScripts.length}</span><LockKeyhole size={12} /></button>}
  </div>
  {tab === 'standups' && isOwner ? <div className="standup-history-panel">
    {standupError && <p className="standup-history-error" role="alert">{standupError}</p>}
    {standupScripts.length ? <div className="standup-history-list">{standupScripts.map((script) => <article className="standup-history-card" key={script.id}>
      <div className="standup-history-header"><div><span className={`standup-history-kind ${script.is_draft ? 'standup-history-kind-draft' : ''}`}>{script.is_draft ? 'ЧЕРНОВИК' : 'МОНОЛОГ'}</span><b>{STYLE_PRESETS.find((preset) => preset.id === script.style)?.title ?? 'Свой стиль'}</b></div><time dateTime={script.updated_at}>{new Intl.DateTimeFormat('ru-RU', { day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit' }).format(new Date(script.updated_at || script.created_at))}</time></div>
      <div className="standup-history-section"><div className="standup-history-label"><FileText size={14} />Ваша история</div><p>{script.story}</p></div>
      {script.is_draft ? <div className="standup-history-draft-note"><span>Черновик сохраняется автоматически и виден только вам.</span><button className="button button-secondary button-small" onClick={onOpenStudio}>Продолжить в студии <ArrowRight size={13} /></button></div> : <div className="standup-history-section"><div className="standup-history-label"><Sparkles size={14} />Сгенерированный стендап</div>{editingScriptId === script.id ? <textarea className="standup-history-editor" value={editingScriptText} onChange={(event) => setEditingScriptText(event.target.value)} maxLength={20000} aria-label="Редактировать стендап" /> : <p className="standup-history-text">{script.generated_text}</p>}<div className="standup-history-actions">{editingScriptId === script.id ? <><button className="button button-primary button-small" onClick={() => void saveHistoryScript(script.id)} disabled={savingScriptId === script.id}>{savingScriptId === script.id ? <LoaderCircle size={13} className="spin" /> : <Check size={13} />}{savingScriptId === script.id ? 'Сохраняем…' : 'Сохранить правки'}</button><button className="button button-secondary button-small" onClick={() => { setEditingScriptId(null); setEditingScriptText(''); }} disabled={savingScriptId === script.id}>Отмена</button></> : <><StandupSpeechPlayer text={script.generated_text} /><button className="button button-secondary button-small" onClick={() => void copyStandup(script.generated_text)}><Copy size={13} />Скопировать стендап</button><button className="button button-ghost button-small" onClick={() => { setEditingScriptId(script.id); setEditingScriptText(script.generated_text); }}><FileText size={13} />Редактировать</button></>}</div></div>}
    </article>)}</div> : loadingStandups ? <div className="standup-history-loading"><LoaderCircle size={17} className="spin" />Загружаем вашу историю…</div> : <EmptyState title="Пока нет сохранённых монологов" text="Начните с личной истории в Студии: черновик и результат появятся здесь. Этот раздел виден только вам." button="Открыть студию" onClick={onOpenStudio} />}
    {standupHasMore && <div className="feed-sentinel"><span>{loadingStandups ? 'Загружаем историю…' : 'В истории есть ещё записи.'}</span><button disabled={loadingStandups} onClick={() => void loadMoreStandups()}>{loadingStandups ? 'Загружаем…' : 'Показать ещё'}</button></div>}
  </div> : tab !== 'standups' ? <>{visible.length ? <div className="feed-grid profile-feed">{visible.map((joke) => <JokeCard key={joke.id} joke={joke} onLike={onLike} onFavorite={onFavorite} onTag={onTag} onProfile={onProfile} onOpen={onOpen} onShare={onShare} onCopy={onCopy} onEdit={tab === 'posts' && isOwner ? onEdit : undefined} />)}</div> : <EmptyState title={tab === 'favorites' ? 'В избранном пока пусто' : isOwner ? 'Профиль пока пуст' : 'Публикаций пока нет'} text={tab === 'favorites' ? 'Сохранённые шутки доступны только вам.' : isOwner ? 'Опубликуйте шутку, чтобы поделиться ею с читателями.' : 'Пользователь ещё не опубликовал шутки.'} button={isOwner && tab === 'posts' ? 'Добавить шутку' : undefined} onClick={onAdd} />}{tab === 'posts' && hasMore && <div className="feed-sentinel"><span>{loadingMore ? 'Загружаем публикации…' : 'Есть ещё публикации.'}</span><button disabled={loadingMore} onClick={() => void onLoadMore()}>{loadingMore ? 'Загружаем…' : 'Показать ещё'}</button></div>}</> : null}</section>;
}

function DetailPage({ joke, similar, onLike, onFavorite, onTag, onProfile, onOpen, onShare, onCopy, onBack, onEdit }: {
  joke: Joke; similar: Joke[]; onLike: (id: string) => void; onFavorite: (id: string) => void; onTag: (tag: string) => void;
  onProfile: (id: string) => void; onOpen: (id: string) => void; onShare: (id: string) => void; onCopy: (id: string) => void; onBack: () => void; onEdit?: (joke: Joke) => void;
}) {
  return <article className="detail-page"><button className="back-link" onClick={onBack}><ArrowRight size={14} className="back-arrow" />Назад к галактике</button><div className="detail-layout"><div className="detail-main"><div className="detail-kicker"><span className="cluster-dot" style={{ background: joke.cluster.color }} />{joke.cluster.name}{joke.isAdult && <span className="adult-badge" aria-label="Для взрослых, 18+">18+</span>}<span>·</span><span>ШУТКА № {joke.id}</span></div><h1>{joke.text.replace(/\n/g, ' ')}</h1><div className="detail-byline"><button className="author-line" onClick={() => onProfile(joke.author.id)}><Avatar user={joke.author} size="normal" /><span><b>{joke.author.username}</b></span></button><span className="detail-date"><Clock3 size={13} />{new Intl.DateTimeFormat('ru-RU', { day: 'numeric', month: 'long', year: 'numeric' }).format(new Date(joke.createdAt))}</span></div><div className="detail-actions"><button className={`button button-secondary ${joke.liked ? 'button-liked' : ''}`} onClick={() => onLike(joke.id)} aria-label={joke.liked ? 'Убрать лайк' : 'Поставить лайк'} aria-pressed={Boolean(joke.liked)}><Heart size={16} fill={joke.liked ? 'currentColor' : 'none'} />{joke.likesCount}</button><button className={`button button-secondary ${joke.favorited ? 'button-liked' : ''}`} onClick={() => onFavorite(joke.id)}><Bookmark size={15} fill={joke.favorited ? 'currentColor' : 'none'} />В избранное</button><button className="button button-ghost" onClick={() => onShare(joke.id)}><Share2 size={15} />Поделиться</button><button type="button" className="button button-ghost" onClick={() => onCopy(joke.id)}><Copy size={15} />Скопировать текст</button>{onEdit && <button className="button button-ghost" onClick={() => onEdit(joke)}>Изменить</button>}</div><div className="detail-tags-block"><span className="section-kicker">СМЫСЛОВЫЕ ТРИГГЕРЫ</span><div className="detail-tags">{joke.triggers.map((tag) => <button key={tag} onClick={() => onTag(tag)}>#{tag}<ArrowUpRight size={11} /></button>)}</div></div><div className="detail-cluster-card"><span className="cluster-dot" style={{ background: joke.cluster.color }} /><div><b>Кластер «{joke.cluster.name}»</b><p>{joke.cluster.description}</p></div><button onClick={() => onTag(`cluster:${joke.cluster.slug}`)} aria-label="Открыть кластер"><ArrowUpRight size={15} /></button></div></div><aside className="detail-side"><span className="detail-side-orbit"><span /></span><span className="detail-side-kicker">НЕБО БЕЗ КОНЦА</span><b>У каждой шутки есть своя орбита.</b><p>Переходите по смысловым тегам и открывайте соседние темы.</p><div className="detail-side-stats"><span><Heart size={14} />{joke.likesCount} оценок</span><span><Bookmark size={14} />{joke.favoritesCount} сохранений</span></div></aside></div><section className="similar-section"><div className="feed-heading"><div><span className="section-kicker">СХОЖАЯ ОРБИТА</span><h2>Похожие шутки <span className="feed-count">{similar.length}</span></h2></div><span className="similar-note"><Compass size={14} />по теме и настроению</span></div>{similar.length ? <div className="feed-grid">{similar.map((item) => <JokeCard key={item.id} joke={item} compact onLike={onLike} onFavorite={onFavorite} onTag={onTag} onProfile={onProfile} onOpen={onOpen} onShare={onShare} onCopy={onCopy} />)}</div> : <EmptyState title="Похожие шутки появятся скоро" text="Загляните в другие кластеры, пока эта орбита наполняется." />}</section></article>;
}

function SeoStatusPage({ siteUrl }: { siteUrl: string }) {
  const [report, setReport] = useState<{ index_now_enabled: boolean; yandex_verified: boolean; google_verified: boolean; sitemap_url: string; key_file: string; public_jokes: number; users: number; tags: number } | null>(null);
  const [message, setMessage] = useState('Проверяем сервер…');
  const [pinging, setPinging] = useState(false);
  const [pingResult, setPingResult] = useState('');
  const [head, setHead] = useState<{ yandex: string; google: string; canonical: string; title: string; robots: string }>({ yandex: '', google: '', canonical: '', title: '', robots: '' });

  // The document title, canonical and robots are written by an effect of the
  // app shell. Reading <head> in the same commit would capture the previous
  // page (e.g. the home canonical), so the check waits one frame.
  const readHead = useCallback(() => {
    const yandex = document.head.querySelector<HTMLMetaElement>('meta[name="yandex-verification"]')?.content ?? '';
    const google = document.head.querySelector<HTMLMetaElement>('meta[name="google-site-verification"]')?.content ?? '';
    const canonical = document.head.querySelector<HTMLLinkElement>('link[rel="canonical"]')?.href ?? '';
    setHead({ yandex, google, canonical, title: document.title, robots: document.head.querySelector<HTMLMetaElement>('meta[name="robots"]')?.content ?? 'index, follow' });
  }, []);

  useLayoutEffect(() => {
    const frame = window.requestAnimationFrame(readHead);
    return () => window.cancelAnimationFrame(frame);
  }, [readHead]);

  useEffect(() => {
    fetch('/api/admin/seo').then(async (response) => {
      const payload = await response.json().catch(() => null);
      if (!response.ok) throw new Error('Серверные проверки доступны администратору: войдите через Яндекс ID. Мета-теги и canonical показаны выше и без входа.');
      setReport(payload);
      setMessage('');
    }).catch((error) => setMessage(error instanceof Error ? error.message : 'Сервер не ответил.'));
  }, []);

  const ping = async () => {
    setPinging(true);
    try {
      const response = await fetch('/api/admin/indexnow', { method: 'POST' });
      const payload = await response.json().catch(() => null);
      if (!response.ok) throw new Error(payload?.error ?? 'Не удалось отправить страницы.');
      setPingResult(`${payload?.count ?? 0} URL · ${(payload?.results ?? []).join(' · ')}`);
    } catch (error) { setPingResult(error instanceof Error ? error.message : 'Не удалось отправить страницы.'); }
    finally { setPinging(false); }
  };

  const copy = (text: string) => { void navigator.clipboard?.writeText(text).then(() => undefined).catch(() => undefined); };
  const sitemapUrl = report?.sitemap_url || `${siteUrl}/sitemap.xml`;
  // A short recap for the owner: what to do next, in the order that matters.
  const nextSteps = head.yandex
    ? (head.google
      ? 'Оба подтверждения на месте. Дальше: карта сайта и «Запросить индексирование» в Search Console.'
      : 'Яндекс готов. По Google: добавьте секрет GOOGLE_VERIFICATION, задеплойте и нажмите «Подтвердить» в Search Console.')
    : 'Сначала добавьте секрет YANDEX_VERIFICATION и задеплойте: без мета-тега Вебмастер не подтвердит права.';
  const rows: Array<{ ok: boolean | null; title: string; detail: string }> = [
    { ok: Boolean(head.yandex), title: 'Мета-тег Яндекса в этой странице', detail: head.yandex ? `yandex-verification = ${head.yandex}` : 'Не найден. Добавьте секрет YANDEX_VERIFICATION и задеплойте заново.' },
    { ok: Boolean(head.google), title: 'Мета-тег Google в этой странице', detail: head.google ? `google-site-verification = ${head.google}` : 'Не найден. Добавьте секрет GOOGLE_VERIFICATION и задеплойте заново.' },
    { ok: report ? report.index_now_enabled : null, title: 'IndexNow (Яндекс и Bing)', detail: report ? (report.index_now_enabled ? `Ключ настроен, файл: ${report.key_file}` : 'INDEXNOW_KEY не настроен на сервере.') : 'Состояние на сервере видно после входа администратора.' },
    { ok: report ? report.yandex_verified : null, title: 'Переменная Яндекса на сервере', detail: report ? (report.yandex_verified ? 'YANDEX_VERIFICATION есть в окружении backend.' : 'Переменная не видна серверу — секрет не добавлен или не было деплоя.') : 'Состояние на сервере видно после входа администратора.' },
    { ok: report ? report.google_verified : null, title: 'Переменная Google на сервере', detail: report ? (report.google_verified ? 'GOOGLE_VERIFICATION есть в окружении backend.' : 'Переменная не задана — это не ошибка, пока Google не подключён.') : 'Состояние на сервере видно после входа администратора.' },
    { ok: true, title: 'Карта сайта', detail: sitemapUrl },
    // Google does not read IndexNow: its index is fed by Search Console and the sitemap.
    { ok: true, title: 'Canonical этой страницы', detail: head.canonical || 'не задан' },
    { ok: true, title: 'Индексируемость', detail: `robots: ${head.robots}; title: ${head.title}` },
  ];

  return <section className="legal-page seo-status-page">
    <header className="legal-page-header">
      <div className="eyebrow"><span className="eyebrow-line" /> ИНДЕКСАЦИЯ · ПРОВЕРКА</div>
      <h1>Проверка <span>индексации.</span></h1>
      <p>Эта страница показывает, что реально отдаёт сервер: мета-теги подтверждения, IndexNow и карту сайта. Ничего вводить не нужно — просто откройте её с телефона.</p>
    </header>

    <section className="legal-panel" aria-labelledby="seo-checks-title">
      <div className="step-kicker"><span>01</span> ЧТО ПРИШЛО В ЭТОМ ДОКУМЕНТЕ</div>
      <h2 id="seo-checks-title">Состояние прямо сейчас</h2>
      <ul className="seo-check-list">
        {rows.map((row) => <li key={row.title} className={row.ok === null ? 'pending' : row.ok ? 'ok' : 'missing'}>
          <span className="seo-check-mark" aria-hidden="true">{row.ok === null ? '…' : row.ok ? '✓' : '!'}</span>
          <span><b>{row.title}</b><small>{row.detail}</small></span>
        </li>)}
      </ul>
      {message && <p className="auth-required-note"><LockKeyhole size={13} />{message}</p>}
      {report && <div className="admin-quick-stats admin-seo-stats"><div><b>{report.public_jokes}</b><span>шуток в карте</span></div><div><b>{report.users}</b><span>профилей</span></div><div><b>{report.tags}</b><span>тегов</span></div></div>}
    </section>

    <section className="legal-panel" aria-labelledby="seo-google-title">
      <div className="step-kicker"><span>02</span> GOOGLE SEARCH CONSOLE</div>
      <h2 id="seo-google-title">Как подключить Google</h2>
      <ol className="seo-steps">
        <li><span><b>Токен подтверждения.</b> Google Search Console выдаёт его при добавлении собственности; он уже должен быть в секрете <code>GOOGLE_VERIFICATION</code>. Если строки выше нет — добавьте секрет и задеплойте, это делает владелец репозитория.</span></li>
        <li><span><b>Добавьте сайт.</b> Откройте <a href="https://search.google.com/search-console/welcome" target="_blank" rel="noreferrer">Search Console</a> и выберите тип «Домен» или «Префикс URL» <code>{siteUrl}/</code>.</span></li>
        <li><span><b>Подтвердите права.</b> Выберите способ «HTML-тег»: Google проверит тег в коде страницы — он уже здесь, в первой карточке. {head.google ? 'Токен найден, можно нажимать «Подтвердить».' : 'Сначала нужен тег из шага 1.'}</span></li>
        <li><span><b>Отправьте карту сайта.</b> «Индексирование → Файлы Sitemap» → добавьте <code>{sitemapUrl}</code>. <button type="button" className="seo-copy-button" onClick={() => copy(sitemapUrl)}>Скопировать адрес</button></span></li>
        <li><span><b>Ускорьте переобход.</b> «Проверка URL» → вставьте <code>{siteUrl}/</code> и <code>{siteUrl}/jokes</code>, затем «Запросить индексирование». Для шуток и профилей хватит карты сайта.</span></li>
        <li><span><b>Что Google не читает.</b> IndexNow — это Яндекс и Bing. Для Google работают карта сайта, ссылки на страницы и «Запросить индексирование»; на новый домен уходит от недель до месяцев.</span></li>
      </ol>
    </section>

    <section className="legal-panel" aria-labelledby="seo-next-title">
      <div className="step-kicker"><span>03</span> КАК ПОЛЬЗОВАТЬСЯ С ТЕЛЕФОНА</div>
      <h2 id="seo-next-title">Проверки без компьютера</h2>
      <ul>
        <li>Мета-теги видны в этом документе: если оба тега на месте, Вебмастер и Search Console подтвердят права при любом адресе.</li>
        <li>Карту сайта можно открыть прямо здесь: <a href={sitemapUrl} target="_blank" rel="noreferrer">sitemap.xml</a> — и отправить этот адрес в консолях.</li>
        <li>«Просмотр кода» на iPhone доступен в Safari через «Поделиться → Сохранить в Файлы», в Chrome — через меню «Просмотреть код» на десктопе. Проще ориентироваться на этот отчёт.</li>
        <li>Если Яндекс пишет «Нет ошибок и рекомендаций» — сайт в порядке, остаётся только ждать переобхода и набирать внешние ссылки.</li>
        <li>Google индексирует новый домен неделями и не любит пустых страниц: свежие шутки и внешние ссылки ускоряют появление в выдаче сильнее, чем повторные запросы.</li>
      </ul>
      <p className="legal-small-note seo-next-step">{nextSteps}</p>
      <div className="admin-seo-actions"><a className="button button-secondary admin-export-button" href={sitemapUrl} target="_blank" rel="noreferrer">Открыть sitemap.xml <ArrowUpRight size={13} /></a><button className="button button-primary" disabled={pinging || !report?.index_now_enabled} onClick={() => void ping()}>{pinging ? <LoaderCircle size={14} className="spin" /> : <Zap size={14} />}{pinging ? 'Отправляем…' : 'Отправить страницы в IndexNow'}</button></div>
      {pingResult && <p className="legal-small-note">{pingResult}</p>}
      <p className="legal-small-note">Служебная страница: в панель редакции можно вернуться по <a href="/admin">/admin</a>. Ссылка на эту проверку есть в футере только у администратора. <button type="button" className="seo-copy-button" onClick={() => copy(`${siteUrl}/seo`)}>Скопировать адрес /seo</button></p>
    </section>
  </section>;
}

function AdminConsole({ jokes, setJokes, onlineMode, showToast, onRefreshTriggers, onOpenRules }: { jokes: Joke[]; setJokes: React.Dispatch<React.SetStateAction<Joke[]>>; onlineMode: boolean; showToast: (message: string) => void; onRefreshTriggers: () => Promise<void>; onOpenRules: () => void }) {
  const [moderationJokes, setModerationJokes] = useState<Joke[]>(jokes);
  const [moderationMessage, setModerationMessage] = useState('');
  const [moderationSearch, setModerationSearch] = useState('');
  const [appliedModerationSearch, setAppliedModerationSearch] = useState('');
  const [editingAdminJoke, setEditingAdminJoke] = useState<Joke | null>(null);
  const [jokePage, setJokePage] = useState(1);
  const [jokeHasMore, setJokeHasMore] = useState(false);
  const [loadingJokes, setLoadingJokes] = useState(false);
  const [scrollNewRowsIntoView, setScrollNewRowsIntoView] = useState(false);
  const [selectedFile, setSelectedFile] = useState<File | null>(null);
  const [payments, setPayments] = useState<any[]>([]);
  const [paymentsMessage, setPaymentsMessage] = useState('Проверяем права доступа…');
  const [job, setJob] = useState<{ id: string; name: string; progress: number; message: string } | null>(null);
  const [uploadBusy, setUploadBusy] = useState(false);
  const [exportBusy, setExportBusy] = useState(false);
  const [seoStatus, setSeoStatus] = useState<{ index_now_enabled: boolean; yandex_verified: boolean; google_verified: boolean; sitemap_url: string; public_jokes: number; users: number; tags: number; key_file: string; seed_paths: string[]; seller_configured?: boolean } | null>(null);
  const [seoMessage, setSeoMessage] = useState('Проверяем настройки индексации…');
  const [seoPinging, setSeoPinging] = useState(false);
  const inputRef = useRef<HTMLInputElement>(null);
  const moderationListRef = useRef<HTMLDivElement>(null);

  const loadModerationPage = useCallback(async (page: number, append: boolean, search = '') => {
    if (!onlineMode) {
      setModerationMessage('Каталог недоступен без сервера. Модерация откроется после запуска сервера и входа администратора.');
      return;
    }
    setLoadingJokes(true);
    try {
      const params = new URLSearchParams({ page: String(page), limit: '30' });
      if (search.trim()) params.set('q', search.trim());
      const response = await fetch(`/api/admin/jokes?${params}`);
      const payload = await response.json().catch(() => null);
      if (!response.ok) throw new Error(payload?.error ?? 'Не удалось загрузить список шуток.');
      const batch: Joke[] = Array.isArray(payload?.jokes) ? payload.jokes : [];
      if (append && batch.length > 0) setScrollNewRowsIntoView(true);
      setModerationJokes((current) => {
        if (!append) return batch;
        const merged = new Map(current.map((item) => [item.id, item]));
        batch.forEach((item) => merged.set(item.id, item));
        return [...merged.values()];
      });
      setJokes((current) => {
        const merged = new Map(current.map((item) => [item.id, item]));
        batch.forEach((item) => merged.set(item.id, item));
        return [...merged.values()];
      });
      setJokePage(payload.page ?? page);
      setJokeHasMore(Boolean(payload.has_more));
      setModerationMessage('');
    } catch (error) {
      setModerationMessage(error instanceof Error ? error.message : 'Не удалось загрузить список шуток.');
    } finally { setLoadingJokes(false); }
  }, [onlineMode, setJokes]);

  useEffect(() => { void loadModerationPage(1, false); }, [loadModerationPage]);

  useEffect(() => {
    if (!scrollNewRowsIntoView) return;
    const list = moderationListRef.current;
    if (list) list.scrollTo({ top: list.scrollHeight, behavior: 'smooth' });
    setScrollNewRowsIntoView(false);
  }, [scrollNewRowsIntoView, moderationJokes.length]);

  useEffect(() => {
    if (!onlineMode) { setPaymentsMessage('История платежей появится после подключения сервера и входа администратора.'); return; }
    fetch('/api/admin/payments').then(async (response) => {
      const payload = await response.json();
      if (!response.ok) throw new Error(payload.error ?? 'Войдите с правами администратора.');
      setPayments(payload.payments ?? []);
      setPaymentsMessage('');
    }).catch((error) => setPaymentsMessage(error instanceof Error ? error.message : 'История платежей пока недоступна.'));
  }, [onlineMode]);

  useEffect(() => {
    if (!onlineMode) { setSeoMessage('Настройки индексации появятся после входа администратора.'); return; }
    fetch('/api/admin/seo').then(async (response) => {
      const payload = await response.json().catch(() => null);
      if (!response.ok) throw new Error(payload?.error ?? 'Индексация недоступна: войдите с правами администратора.');
      setSeoStatus(payload);
      setSeoMessage('');
    }).catch((error) => setSeoMessage(error instanceof Error ? error.message : 'Не удалось получить настройки индексации.'));
  }, [onlineMode]);

  const pingIndexNow = async () => {
    setSeoPinging(true);
    try {
      const response = await fetch('/api/admin/indexnow', { method: 'POST' });
      const payload = await response.json().catch(() => null);
      if (!response.ok) throw new Error(payload?.error ?? 'Не удалось отправить страницы в IndexNow.');
      const results: string[] = payload?.results ?? [];
      showToast(results.length ? `IndexNow: ${results.join(' · ')}` : 'IndexNow не ответил.');
      setSeoMessage(`Отправлено URL: ${payload?.count ?? 0}. ${results.join(' · ')}`);
    } catch (error) {
      showToast(error instanceof Error ? error.message : 'Не удалось отправить страницы в IndexNow.');
    } finally { setSeoPinging(false); }
  };

  useEffect(() => {
    if (!job?.id) return;
    const timer = window.setInterval(() => {
      fetch(`/api/admin/imports/${encodeURIComponent(job.id)}`).then((response) => response.ok ? response.json() : null).then((status) => {
        if (!status) return;
        const progress = status.total_rows ? Math.round(status.processed_rows * 100 / status.total_rows) : 0;
        const finished = status.status === 'completed' || status.status === 'failed';
        setJob((current) => current ? { ...current, progress: finished ? 100 : progress, message: status.status === 'completed' ? `Импорт завершён: обработано ${status.processed_rows} строк.${status.error ? ` Примечание: ${status.error}` : ''}` : status.status === 'failed' ? `Импорт завершился с ошибкой: ${status.error || 'не удалось обработать файл.'}` : `Обработано ${status.processed_rows} из ${status.total_rows}${status.error ? ` · ${status.error}` : ''}` } : current);
        if (finished) window.clearInterval(timer);
      }).catch(() => undefined);
    }, 1300);
    return () => window.clearInterval(timer);
  }, [job?.id]);

  const upload = async () => {
    const file = selectedFile;
    if (!file) { showToast('Сначала выберите CSV-файл.'); return; }
    if (file.size > 10 * 1024 * 1024) { showToast('Размер CSV не должен превышать 10 МБ.'); return; }
    setUploadBusy(true);
    setJob({ id: '', name: file.name, progress: 3, message: 'Проверяем структуру файла…' });
    try {
      const form = new FormData(); form.append('file', file);
      const response = await fetch('/api/admin/import-csv', { method: 'POST', body: form });
      const payload = await response.json();
      if (!response.ok) throw new Error(payload.error ?? 'Нет доступа к импорту.');
      setJob({ id: String(payload.job_id), name: file.name, progress: 0, message: `В очереди ${payload.total_rows} строк.` });
      setSelectedFile(null);
      if (inputRef.current) inputRef.current.value = '';
      showToast('Импорт добавлен в фоновую очередь.');
    } catch (error) {
      setJob((current) => current ? { ...current, progress: 100, message: error instanceof Error ? error.message : 'Не удалось запустить импорт.' } : current);
    } finally { setUploadBusy(false); }
  };

  const exportAllJokes = async () => {
    if (!onlineMode) {
      showToast('Экспорт доступен после подключения к серверу.');
      return;
    }
    setExportBusy(true);
    try {
      await downloadAdminJokesCSV();
      showToast('CSV со всеми сохранёнными шутками скачан.');
    } catch (error) {
      showToast(error instanceof Error ? error.message : 'Не удалось скачать CSV со всеми шутками.');
    } finally {
      setExportBusy(false);
    }
  };

  const searchModeration = (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const query = moderationSearch.trim();
    setAppliedModerationSearch(query);
    setJokePage(1);
    void loadModerationPage(1, false, query);
  };
  const clearModerationSearch = () => {
    setModerationSearch('');
    setAppliedModerationSearch('');
    setJokePage(1);
    void loadModerationPage(1, false, '');
  };

  const adminRequest = async (joke: Joke, method: 'PATCH' | 'DELETE', body?: Record<string, unknown>) => {
    if (!onlineMode) throw new Error('Модерация доступна после запуска сервера.');
    const response = await fetch(`/api/admin/jokes/${encodeURIComponent(joke.id)}`, { method, headers: { 'Content-Type': 'application/json' }, body: body ? JSON.stringify(body) : undefined });
    const payload = await response.json().catch(() => null);
    if (!response.ok) throw new Error(payload?.error ?? 'Действие недоступно.');
    if (method === 'DELETE') {
      setModerationJokes((current) => current.filter((item) => item.id !== joke.id));
      setJokes((current) => current.filter((item) => item.id !== joke.id));
    } else {
      setModerationJokes((current) => current.map((item) => item.id === joke.id ? payload : item));
      setJokes((current) => current.map((item) => item.id === joke.id ? payload : item));
    }
    void onRefreshTriggers();
    return payload;
  };
  const editJoke = (joke: Joke) => setEditingAdminJoke(joke);
  const toggleAdult = async (joke: Joke) => {
    try { await adminRequest(joke, 'PATCH', { is_adult: !joke.isAdult }); showToast(joke.isAdult ? 'Метка 18+ снята.' : 'Шутка отмечена как 18+.'); }
    catch (error) { showToast(error instanceof Error ? error.message : 'Не удалось обновить метку 18+.'); }
  };
  const deleteJoke = async (joke: Joke) => {
    if (!window.confirm('Удалить эту шутку без возможности восстановления?')) return;
    try { await adminRequest(joke, 'DELETE'); showToast('Шутка удалена.'); }
    catch (error) { showToast(error instanceof Error ? error.message : 'Не удалось удалить шутку.'); }
  };
  const paymentStatusLabel = (status: string) => ({ succeeded: 'Оплачен', pending: 'Ожидает оплаты', canceled: 'Отменён', failed: 'Ошибка оплаты' }[status] ?? 'Обрабатывается');
  const paymentPackageLabel = (code: string) => ({ pack_50: 'Пакет 50', pack_100: 'Пакет 100', pack_200: 'Пакет 200' }[code] ?? 'Пакет генераций');

  return <section className="admin-page"><div className="page-intro"><div className="eyebrow"><span className="eyebrow-line" /> УПРАВЛЕНИЕ ГАЛАКТИКОЙ</div><h1>Панель <span>редакции.</span></h1><p>Импортируйте коллекции, находите и редактируйте шутки, следите за платежами.</p></div><div className="admin-notice"><Shield size={18} /><div><b>Доступ только для роли «администратор»</b><span>Действия защищены серверной проверкой. Назначьте роль в таблице users после входа через Яндекс ID.</span></div><a href="/auth/yandex/login" className="button button-secondary">Войти через Яндекс <ArrowUpRight size={14} /></a></div><div className="admin-grid"><section className="panel import-panel"><div className="step-kicker"><span>01</span> МАССОВЫЙ ИМПОРТ</div><h2>Загрузить CSV</h2><p>UTF-8, разделитель «;». Колонки: <code>id;text;triggers;cluster</code>.</p><input ref={inputRef} type="file" accept=".csv,text/csv" hidden onChange={(event) => setSelectedFile(event.target.files?.[0] ?? null)} /><button className="csv-dropzone" onClick={() => inputRef.current?.click()}><Upload size={23} /><b>{selectedFile?.name ?? 'Выберите CSV-файл'}</b><small>{selectedFile ? `${(selectedFile.size / 1024).toFixed(1)} КБ · готов к загрузке` : 'Максимальный размер — 10 МБ · до 50 000 строк'}</small></button><div className="import-meta"><span><Zap size={13} />До 15 шуток в секунду</span><span><Sparkles size={13} />Теги и эмбеддинги автоматически</span></div><button className="button button-primary import-button" disabled={uploadBusy || !selectedFile} onClick={() => void upload()}>{uploadBusy ? <LoaderCircle size={15} className="spin" /> : <Upload size={15} />}{uploadBusy ? 'Запускаем…' : 'Начать импорт'}<ArrowRight size={14} /></button>{job && <div className="import-result"><div className="progress-track"><span style={{ width: `${job.progress}%` }} /></div><b>{job.name}</b><br />{job.message}</div>}</section><section className="panel admin-queue"><div className="step-kicker"><span>02</span> СЛУЖЕБНАЯ ИНФОРМАЦИЯ</div><h2>Очередь и правила</h2><div className="admin-quick-stats"><div><b>{clusters.length}</b><span>кластеров по умолчанию</span></div><div><b>{moderationJokes.length}</b><span>шуток на странице</span></div></div><div className="queue-empty"><span><Clock3 size={17} /></span><b>Импорт работает в фоне</b><small>Статус задачи обновляется автоматически. Ошибки строк отображаются в карточке задания.</small></div></section></div>
    <section className="panel admin-moderation"><div className="admin-section-heading"><div><div className="step-kicker"><span>03</span> МОДЕРАЦИЯ</div><h2>Последние шутки</h2></div><div className="admin-section-actions"><span>{moderationJokes.length} шуток загружено · страница {jokePage}</span><button className="button button-secondary admin-export-button" type="button" onClick={() => void exportAllJokes()} disabled={exportBusy || !onlineMode} title="Экспортирует всю серверную коллекцию, а не только загруженные страницы" aria-label="Скачать CSV со всеми сохранёнными шутками">{exportBusy ? <LoaderCircle size={13} className="spin" /> : <Download size={13} />}{exportBusy ? 'Готовим CSV…' : 'Скачать все шутки CSV'}</button></div></div><form className="admin-search-form" onSubmit={searchModeration}><Search size={15} aria-hidden="true" /><input type="search" aria-label="Поиск шуток по словам" placeholder="Слова из шутки" value={moderationSearch} onChange={(event) => setModerationSearch(event.target.value)} /><button className="button button-secondary" type="submit" disabled={loadingJokes}>{loadingJokes ? <LoaderCircle size={13} className="spin" /> : <Search size={13} />}Найти</button>{appliedModerationSearch && <button className="admin-search-clear" type="button" onClick={clearModerationSearch}>Сбросить</button>}</form>{moderationMessage && <p className="admin-payment-message"><LockKeyhole size={14} />{moderationMessage}</p>}<div className="admin-joke-list" ref={moderationListRef}>{moderationJokes.map((joke) => <div className="admin-joke-row" key={joke.id}><span className="cluster-dot" style={{ background: joke.cluster.color }} /><div className="admin-joke-copy"><b>{truncateJokePreview(joke.text.replace(/\n/g, ' '))}</b><small>№ {joke.id} · {joke.cluster.name}{joke.isAdult && <span className="adult-badge" aria-label="Для взрослых, 18+">18+</span>}</small></div><button className="admin-row-action" onClick={() => editJoke(joke)}>Изменить</button><button className="admin-row-action" onClick={() => void toggleAdult(joke)}>{joke.isAdult ? 'Снять 18+' : '18+'}</button><button className="admin-row-delete" onClick={() => void deleteJoke(joke)} aria-label="Удалить шутку">×</button></div>)}{moderationJokes.length === 0 && !loadingJokes && <p className="admin-payment-message">{appliedModerationSearch ? 'По этим словам ничего не найдено.' : 'Шуток пока нет.'}</p>}</div>{jokeHasMore && <div className="admin-pagination"><button className="button button-secondary" disabled={loadingJokes} onClick={() => void loadModerationPage(jokePage + 1, true, appliedModerationSearch)}>{loadingJokes ? <LoaderCircle size={14} className="spin" /> : <ChevronDown size={14} />}Загрузить ещё шутки</button></div>}{loadingJokes && moderationJokes.length === 0 && <p className="admin-payment-message">Загружаем коллекцию…</p>}</section>
<section className="panel admin-payments"><div className="admin-section-heading"><div><div className="step-kicker"><span>04</span> ОПЛАТЫ</div><h2>История платежей</h2></div><CreditCard size={17} /></div>{paymentsMessage ? <p className="admin-payment-message"><LockKeyhole size={14} />{paymentsMessage}</p> : payments.length ? <div className="payment-table">{payments.map((payment) => <div className="payment-row" key={payment.id}><span>{payment.username}</span><span>{paymentPackageLabel(payment.package_code)}</span><span>{payment.credits_amount} генераций</span><b>{payment.amount_rub} ₽</b><small>{paymentStatusLabel(payment.status)}</small></div>)}</div> : <p className="admin-payment-message">Платежей пока нет.</p>}</section>
    <section className="panel admin-seo"><div className="admin-section-heading"><div><div className="step-kicker"><span>05</span> ИНДЕКСАЦИЯ</div><h2>Поисковые системы</h2></div><Search size={17} /></div>{seoMessage && <p className="admin-payment-message"><LockKeyhole size={14} />{seoMessage}</p>}{seoStatus && <><div className="admin-quick-stats admin-seo-stats"><div><b>{seoStatus.public_jokes}</b><span>шуток в карте</span></div><div><b>{seoStatus.users}</b><span>профилей</span></div><div><b>{seoStatus.tags}</b><span>тегов</span></div></div><ul className="admin-seo-checks"><li className={seoStatus.index_now_enabled ? 'ok' : 'missing'}><Check size={13} />IndexNow {seoStatus.index_now_enabled ? 'включён' : 'не настроен: добавьте INDEXNOW_KEY'}</li><li className={seoStatus.yandex_verified ? 'ok' : 'missing'}><Check size={13} />Яндекс Вебмастер {seoStatus.yandex_verified ? 'подтверждён' : 'ждёт YANDEX_VERIFICATION'}</li><li className={seoStatus.google_verified ? 'ok' : 'missing'}><Check size={13} />Google Search Console {seoStatus.google_verified ? 'подтверждён' : 'ждёт GOOGLE_VERIFICATION'}</li><li className={seoStatus.seller_configured ? 'ok' : 'missing'}><Check size={13} />Реквизиты продавца {seoStatus.seller_configured ? 'заполнены' : 'не настроены: SELLER_NAME, SELLER_INN, SELLER_EMAIL'}</li></ul><div className="admin-seo-actions"><a className="button button-secondary admin-export-button" href={seoStatus.sitemap_url} target="_blank" rel="noreferrer">Открыть sitemap.xml <ArrowUpRight size={13} /></a><button className="button button-primary" disabled={!seoStatus.index_now_enabled || seoPinging} onClick={() => void pingIndexNow()}>{seoPinging ? <LoaderCircle size={14} className="spin" /> : <Zap size={14} />}{seoPinging ? 'Отправляем…' : 'Отправить страницы в IndexNow'}</button></div><p className="admin-seo-hint">Публикация и правка шутки уже уведомляют IndexNow автоматически (шутка, автор, кластер, теги). Кнопка выше отправляет постоянные разделы: главную, /jokes, /rules, оферту, тарифы, реквизиты и все кластеры. {seoStatus.index_now_enabled && <>Файл ключа: <a href={seoStatus.key_file} target="_blank" rel="noreferrer">{seoStatus.key_file}</a>.</>}</p></>}</section>
{editingAdminJoke && <AddJokeModal initialJoke={editingAdminJoke} adminMode onlineMode={onlineMode} authRequired={false} onOpenRules={() => { setEditingAdminJoke(null); window.setTimeout(onOpenRules, 0); }} onClose={() => setEditingAdminJoke(null)} onToast={showToast} onSave={(updated) => {
      setModerationJokes((current) => current.map((item) => item.id === updated.id ? updated : item));
      setJokes((current) => current.map((item) => item.id === updated.id ? updated : item));
      setEditingAdminJoke(null);
      void onRefreshTriggers();
      showToast('Изменения сохранены.');
    }} />}
  </section>;
}

function ModalFrame({ children, onClose, className = '' }: { children: React.ReactNode; onClose: () => void; className?: string }) {
  useLayoutEffect(() => {
    const body = document.body;
    const root = document.documentElement;
    const scrollY = window.scrollY;
    const previousBodyStyles = {
      position: body.style.position,
      top: body.style.top,
      left: body.style.left,
      width: body.style.width,
      overflow: body.style.overflow,
      paddingRight: body.style.paddingRight,
    };
    const previousRootOverflow = root.style.overflow;
    const scrollbarWidth = window.innerWidth - root.clientWidth;
    const currentPaddingRight = Number.parseFloat(window.getComputedStyle(body).paddingRight) || 0;

    body.style.position = 'fixed';
    body.style.top = `-${scrollY}px`;
    body.style.left = '0';
    body.style.width = '100%';
    body.style.overflow = 'hidden';
    if (scrollbarWidth > 0) body.style.paddingRight = `${currentPaddingRight + scrollbarWidth}px`;
    root.style.overflow = 'hidden';

    return () => {
      body.style.position = previousBodyStyles.position;
      body.style.top = previousBodyStyles.top;
      body.style.left = previousBodyStyles.left;
      body.style.width = previousBodyStyles.width;
      body.style.overflow = previousBodyStyles.overflow;
      body.style.paddingRight = previousBodyStyles.paddingRight;
      root.style.overflow = previousRootOverflow;
      window.scrollTo({ top: scrollY, left: 0, behavior: 'instant' });
    };
  }, []);

  return <div className="modal-backdrop" onMouseDown={(event) => { if (event.target === event.currentTarget) onClose(); }}><div className={`modal-frame ${className}`} role="dialog" aria-modal="true">{children}</div></div>;
}

function OnboardingModal({ step, setStep, onClose }: { step: number; setStep: React.Dispatch<React.SetStateAction<number>>; onClose: () => void }) {
  const slide = ONBOARDING[step];
  const Icon = slide.icon;
  return <ModalFrame onClose={onClose} className="onboarding-modal">
    <button className="modal-close" onClick={onClose} aria-label="Закрыть"><X size={17} /></button>
    <div className="onboarding-visual">
      <div className={`onboarding-orbit-art onboarding-art-${step}`}>
        <span className="onboarding-ring ring-a" /><span className="onboarding-ring ring-b" />
        <span className="onboarding-core"><Icon size={23} /></span>
        <i className="onboarding-spark spark-a">✦</i><i className="onboarding-spark spark-b">✧</i>
      </div>
      <div className="onboarding-micro-copy"><span>JOKEGALAXY</span><span>ВАША ОРБИТА ЮМОРА</span></div>
    </div>
    <div className="onboarding-copy">
      <span className="onboarding-eyebrow">{slide.eyebrow}</span>
      <h2 className="onboarding-title">{slide.title}</h2>
      <p className="onboarding-description">{slide.text}</p>
      <div className="onboarding-progress">{ONBOARDING.map((item, index) => <button key={item.eyebrow} className={index === step ? 'progress-dot progress-dot-active' : 'progress-dot'} onClick={() => setStep(index)} aria-label={`Экран ${index + 1}`} />)}<span>{String(step + 1).padStart(2, '0')} <i>/ 04</i></span></div>
      <div className="onboarding-actions">
        <button className="onboarding-next" type="button" onClick={step === ONBOARDING.length - 1 ? onClose : () => setStep((value) => value + 1)}>
          <span className="onboarding-next-label">{step === ONBOARDING.length - 1 ? 'Начать исследование' : 'Далее'} <span className="next-arrow" aria-hidden="true">→</span></span>
        </button>
        <button type="button" onClick={onClose}>Пропустить</button>
      </div>
    </div>
  </ModalFrame>;
}

function AddJokeModal({ onClose, onSave, onToast, onlineMode, authRequired, initialJoke, adminMode = false, onOpenRules }: { onClose: () => void; onSave: (joke: Joke) => void; onToast: (message: string) => void; onlineMode: boolean; authRequired: boolean; initialJoke?: Joke; adminMode?: boolean; onOpenRules: () => void }) {
  const [text, setText] = useState(initialJoke?.text ?? '');
  const [clusterSlug, setClusterSlug] = useState(initialJoke?.cluster.slug ?? clusters[0].slug);
  const [triggers, setTriggers] = useState<string[]>(initialJoke?.triggers ?? []);
  const [isAdult, setIsAdult] = useState(initialJoke?.isAdult ?? false);
  const [analyzing, setAnalyzing] = useState(false);
  const [saving, setSaving] = useState(false);
  const [searchingSimilar, setSearchingSimilar] = useState(false);
  const [similarJokes, setSimilarJokes] = useState<Joke[]>([]);
  const [similarSearchMessage, setSimilarSearchMessage] = useState('');
  const currentCluster = clusters.find((cluster) => cluster.slug === clusterSlug) ?? clusters[0];
  const searchSimilar = async () => {
    const query = text.trim();
    if (query.length < 8) { onToast('Сначала напишите шутку, чтобы искать похожие.'); return; }
    if (!onlineMode) { onToast('Поиск похожих шуток доступен после подключения сервера.'); return; }
    setSearchingSimilar(true);
    setSimilarJokes([]);
    setSimilarSearchMessage('Ищем похожие шутки…');
    try {
      const response = await searchJokes(query, 'semantic');
      const candidates = response.results ?? [...response.keyword_results, ...response.semantic_results];
      const unique = new Map(candidates.map((joke) => [joke.id, joke]));
      const results = [...unique.values()].filter((joke) => joke.id !== initialJoke?.id).slice(0, 6);
      setSimilarJokes(results);
      setSimilarSearchMessage(results.length
        ? `Похожих шуток: ${results.length}. Публиковать можно — блокируются только точные копии текста.`
        : 'Похожих шуток нет. Система блокирует только точные копии текста.');
    } catch (error) {
      setSimilarSearchMessage(error instanceof Error ? error.message : 'Не удалось найти похожие шутки.');
    } finally { setSearchingSimilar(false); }
  };
  const analyze = async () => {
    if (text.trim().length < 8) { onToast('Добавьте немного контекста, чтобы ИИ понял шутку.'); return; }
    setAnalyzing(true);
    try {
      const response = await analyzeJoke(text);
      setTriggers(response.triggers ?? []);
      if (response.cluster) setClusterSlug(response.cluster);
    } catch {
      const words = text.toLocaleLowerCase('ru').match(/[а-яё]{4,}/gi) ?? [];
      setTriggers([...new Set(words)].slice(0, 7));
    } finally { setAnalyzing(false); }
  };
  const save = async () => {
    if (!onlineMode) { onToast('Публикация доступна после подключения сервера.'); return; }
    if (authRequired) { onToast('Войдите через Яндекс ID, чтобы опубликовать шутку.'); return; }
    if (text.trim().length < 8) { onToast('Сначала напишите шутку.'); return; }
    setSaving(true);
    try {
      const input = { text: text.trim(), cluster: clusterSlug, triggers, isAdult };
      const joke = initialJoke
        ? adminMode
          ? await updateAdminJoke(initialJoke.id, input)
          : await updateJoke(initialJoke.id, input)
        : await submitJoke(input.text, input.cluster, input.triggers, input.isAdult);
      if (!joke?.id || !joke.cluster) throw new Error('Сервер не подтвердил публикацию.');
      onSave(joke);
    } catch (error) {
      onToast(error instanceof Error ? error.message : 'Не удалось опубликовать шутку.');
    } finally { setSaving(false); }
  };
  return <ModalFrame onClose={onClose} className="add-modal"><div className="modal-header"><span className="modal-orbit-icon"><Plus size={17} /></span><div><span className="section-kicker">{initialJoke ? 'ПУБЛИКАЦИЯ' : 'ПОПОЛНИТЬ ГАЛАКТИКУ'}</span><h2>{initialJoke ? 'Редактировать шутку' : 'Поделитесь смешным'}</h2></div><button className="modal-close-inline" onClick={onClose} aria-label="Закрыть"><X size={17} /></button></div>{initialJoke && <p className="modal-intro">Обновите текст, тему и настройки публикации.</p>}<label className="field-label" htmlFor="joke-text">Текст шутки</label><textarea id="joke-text" className="modal-textarea" value={text} onChange={(event) => { setText(event.target.value); setSimilarJokes([]); setSimilarSearchMessage(''); }} placeholder="Целиком, с паузами" maxLength={1400} /><div className="textarea-foot"><div className="textarea-actions"><button className="ai-analyze-link" onClick={() => void analyze()} disabled={analyzing}>{analyzing ? <LoaderCircle size={14} className="spin" /> : <Wand2 size={14} />}{analyzing ? 'Анализируем…' : 'Подобрать теги и кластер'}</button><button className="ai-analyze-link similar-search-button" onClick={() => void searchSimilar()} disabled={searchingSimilar || !onlineMode || text.trim().length < 8}>{searchingSimilar ? <LoaderCircle size={14} className="spin" /> : <Search size={14} />}{searchingSimilar ? 'Ищем похожие…' : 'Поиск похожих шуток'}</button></div><span>{text.length} / 1400</span></div>{similarSearchMessage && <div className="similar-search-results" role="status"><p>{similarSearchMessage}</p>{similarJokes.length > 0 && <ul>{similarJokes.map((joke) => <li key={joke.id}><small>№ {joke.id} · {joke.cluster.name}</small><span>{truncateJokePreview(joke.text)}</span></li>)}</ul>}</div>}<label className="field-label" htmlFor="cluster-select">Кластер</label><div className="select-wrap"><span className="cluster-dot" style={{ background: currentCluster.color }} /><select id="cluster-select" value={clusterSlug} onChange={(event) => setClusterSlug(event.target.value)}>{clusters.map((cluster) => <option value={cluster.slug} key={cluster.slug}>{cluster.name}</option>)}</select><ChevronDown size={15} /></div><div className="cluster-description">{currentCluster.description}</div><label className="adult-flag-option"><input type="checkbox" checked={isAdult} onChange={(event) => setIsAdult(event.target.checked)} /><span><b>18+ · для взрослых</b><small>Скрывать от пользователей младше 18 лет</small></span></label>{triggers.length > 0 && <div className="draft-trigger-wrap"><span className="field-label">ИИ предложил теги</span><div className="draft-triggers">{triggers.map((trigger) => <span key={trigger}>#{trigger}<button onClick={() => setTriggers((current) => current.filter((tag) => tag !== trigger))} aria-label={`Удалить тег ${trigger}`}><X size={11} /></button></span>)}</div></div>}{!onlineMode && <p className="auth-required-note"><LockKeyhole size={13} />Публикация появится после подключения сервера.</p>}{onlineMode && authRequired && <p className="auth-required-note"><LockKeyhole size={13} />Для публикации нужна авторизация. <a href="/auth/yandex/login">Войти через Яндекс ID</a></p>}<div className="modal-footer"><span><LockKeyhole size={13} /><span>Публикуя, вы соглашаетесь с <a className="modal-rules-link" href="/rules" onClick={(event) => { event.preventDefault(); onOpenRules(); }}>правилами сообщества</a></span></span><button className="button button-primary" onClick={() => void save()} disabled={saving || authRequired || text.trim().length < 8}>{saving ? <LoaderCircle size={15} className="spin" /> : <Sparkles size={15} />}{saving ? (initialJoke ? 'Сохраняем…' : 'Публикуем…') : (initialJoke ? 'Сохранить' : 'Опубликовать')}<ArrowRight size={14} /></button></div></ModalFrame>;
}

function CreditsModal({ onClose, credits, backendAvailable, authenticated, email, onToast }: { onClose: () => void; credits: number; backendAvailable: boolean; authenticated: boolean; email: string; onToast: (message: string) => void }) {
  const packages = [
    { code: 'pack_50', count: 50, price: 50, label: 'На пробу', featured: false },
    { code: 'pack_100', count: 100, price: 80, label: 'Больше генераций', featured: true },
    { code: 'pack_200', count: 200, price: 140, label: 'Для регулярных выходов', featured: false },
  ];
  const [pending, setPending] = useState('');
  const [receiptEmail, setReceiptEmail] = useState(email);
  const buy = async (item: typeof packages[number]) => {
    if (!backendAvailable) { onToast('Пополнение доступно после подключения сервера.'); return; }
    if (!authenticated) { onToast('Войдите через Яндекс ID, чтобы оплатить пакет генераций.'); return; }
    if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(receiptEmail.trim())) { onToast('Укажите email для электронного чека.'); return; }
    setPending(item.code);
    try {
      const response = await fetch('/api/payments/create', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ package_code: item.code, email: receiptEmail.trim() }) });
      const payload = await response.json().catch(() => null);
      if (response.ok && payload?.confirmation_url) { window.location.assign(payload.confirmation_url); return; }
      throw new Error(payload?.error ?? 'Не удалось создать платёж.');
    } catch (error) {
      onToast(error instanceof Error ? error.message : 'Не удалось связаться с ЮKassa.');
    } finally { setPending(''); }
  };
  return <ModalFrame onClose={onClose} className="credits-modal"><div className="modal-header"><span className="modal-orbit-icon credit-modal-icon"><Zap size={17} fill="currentColor" /></span><div><span className="section-kicker">ВАШ БАЛАНС · {credits} ГЕНЕРАЦИЙ</span><h2>Ещё немного сцены?</h2></div><button className="modal-close-inline" onClick={onClose} aria-label="Закрыть"><X size={17} /></button></div><p className="modal-intro">Одна генерация — один готовый вариант монолога. Выберите пакет, который подходит вашему темпу.</p>{!backendAvailable ? <p className="auth-required-note"><LockKeyhole size={13} />Оплата появится после подключения сервера.</p> : !authenticated ? <p className="auth-required-note"><LockKeyhole size={13} />Чтобы продолжить, <a href="/auth/yandex/login">войдите через Яндекс ID</a>.</p> : <><label className="field-label receipt-email-label" htmlFor="receipt-email">Email для электронного чека</label><input id="receipt-email" className="receipt-email-input" type="email" autoComplete="email" value={receiptEmail} onChange={(event) => setReceiptEmail(event.target.value)} placeholder="Ваш email" /><div className="package-list">{packages.map((item) => <button key={item.code} className={`package-option ${item.featured ? 'package-featured' : ''}`} onClick={() => void buy(item)} disabled={Boolean(pending)}><span className="package-radio"><i /></span><span className="package-copy"><b>{item.count} <small>генераций</small></b><span>{item.label}</span></span><span className="package-price">{pending === item.code ? <LoaderCircle size={17} className="spin" /> : <>{item.price}<small> ₽</small></>}</span>{item.featured && <span className="package-ribbon">ВЫГОДНЕЕ</span>}</button>)}</div><div className="payment-secure"><LockKeyhole size={13} /><span>Безопасная оплата через ЮKassa · электронный чек по 54-ФЗ</span><CreditCard size={16} /></div></>}{!authenticated && <div className="bonus-note"><Sparkles size={14} /><span>После входа новый аккаунт получит стартовые 50 генераций.</span></div>}<div className="purchase-legal-note">Нажимая на пакет, вы принимаете <a href="/offer">публичную оферту</a>. <a href="/requisites">Реквизиты исполнителя</a> · <a href="/payments">тарифы и условия</a>.</div></ModalFrame>;
}

export default App;
