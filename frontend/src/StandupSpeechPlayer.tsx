import { useEffect, useRef, useState } from 'react';
import { Pause, Play, Square, Volume2 } from 'lucide-react';

type PlaybackStatus = 'idle' | 'speaking' | 'paused';
type ActivePlayback = { utterance: SpeechSynthesisUtterance; reset: () => void };

let activePlayback: ActivePlayback | null = null;

function cancelActivePlayback() {
  const current = activePlayback;
  activePlayback = null;
  if (typeof window !== 'undefined' && 'speechSynthesis' in window) {
    window.speechSynthesis.cancel();
  }
  current?.reset();
}

export default function StandupSpeechPlayer({ text }: { text: string }) {
  const [status, setStatus] = useState<PlaybackStatus>('idle');
  const [hasError, setHasError] = useState(false);
  const utteranceRef = useRef<SpeechSynthesisUtterance | null>(null);
  const previousTextRef = useRef(text);
  const supported = typeof window !== 'undefined'
    && 'speechSynthesis' in window
    && typeof SpeechSynthesisUtterance !== 'undefined';

  useEffect(() => {
    return () => {
      if (activePlayback?.utterance === utteranceRef.current) {
        activePlayback = null;
        window.speechSynthesis.cancel();
        utteranceRef.current = null;
      }
    };
  }, []);

  useEffect(() => {
    if (previousTextRef.current !== text && activePlayback?.utterance === utteranceRef.current) {
      cancelActivePlayback();
    }
    previousTextRef.current = text;
  }, [text]);

  const finishPlayback = (utterance: SpeechSynthesisUtterance, failed = false) => {
    if (utteranceRef.current !== utterance) return;
    utteranceRef.current = null;
    if (activePlayback?.utterance === utterance) activePlayback = null;
    setStatus('idle');
    if (failed) setHasError(true);
  };

  const startPlayback = () => {
    const speechText = text.trim();
    if (!supported || !speechText) return;

    cancelActivePlayback();
    setHasError(false);

    const utterance = new SpeechSynthesisUtterance(speechText);
    utterance.lang = 'ru-RU';
    utterance.rate = 0.95;
    const russianVoice = window.speechSynthesis.getVoices().find((voice) => voice.lang.toLowerCase().startsWith('ru'));
    if (russianVoice) utterance.voice = russianVoice;

    utteranceRef.current = utterance;
    activePlayback = { utterance, reset: () => finishPlayback(utterance) };
    utterance.onstart = () => {
      if (utteranceRef.current === utterance) setStatus('speaking');
    };
    utterance.onpause = () => {
      if (utteranceRef.current === utterance) setStatus('paused');
    };
    utterance.onresume = () => {
      if (utteranceRef.current === utterance) setStatus('speaking');
    };
    utterance.onend = () => finishPlayback(utterance);
    utterance.onerror = (event) => finishPlayback(utterance, event.error !== 'canceled' && event.error !== 'interrupted');

    setStatus('speaking');
    try {
      window.speechSynthesis.speak(utterance);
    } catch {
      finishPlayback(utterance, true);
    }
  };

  const togglePlayback = () => {
    if (status === 'idle') {
      startPlayback();
      return;
    }
    if (!supported || activePlayback?.utterance !== utteranceRef.current) {
      setStatus('idle');
      return;
    }
    if (status === 'speaking') {
      window.speechSynthesis.pause();
      setStatus('paused');
    } else {
      window.speechSynthesis.resume();
      setStatus('speaking');
    }
  };

  const stopPlayback = () => {
    if (activePlayback?.utterance === utteranceRef.current) cancelActivePlayback();
    else setStatus('idle');
    setHasError(false);
  };

  const toggleLabel = status === 'idle'
    ? 'Прослушать стендап'
    : status === 'speaking' ? 'Поставить озвучивание на паузу' : 'Продолжить озвучивание';

  return <div className="speech-playback">
    <button
      type="button"
      className="button button-secondary button-small speech-playback-toggle"
      onClick={togglePlayback}
      disabled={!supported || !text.trim()}
      aria-label={supported ? toggleLabel : 'Озвучивание не поддерживается браузером'}
      title={supported ? toggleLabel : 'Озвучивание не поддерживается браузером'}
    >
      {status === 'speaking' ? <Pause size={14} /> : status === 'paused' ? <Play size={14} /> : <Volume2 size={14} />}
      {status === 'speaking' ? 'Пауза' : status === 'paused' ? 'Продолжить' : 'Слушать'}
    </button>
    {status !== 'idle' && <button
      type="button"
      className="button button-ghost button-small speech-playback-stop"
      onClick={stopPlayback}
      aria-label="Остановить озвучивание стендапа"
      title="Остановить"
    ><Square size={13} /></button>}
    {hasError && <span className="speech-playback-error" role="status">Не удалось включить озвучивание</span>}
  </div>;
}
