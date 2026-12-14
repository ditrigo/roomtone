import { Check, Info, X } from 'lucide-react';
import { createContext, useCallback, useContext, useEffect, useRef, useState } from 'react';
import type { ReactNode } from 'react';
import { t } from '../i18n';
import { IconButton } from './ui';

const Toast = createContext<((text: string, error?: boolean) => void) | null>(null);

export function Feedback({ children }: { children: ReactNode }) {
  const [notice, setNotice] = useState<{ text: string; error: boolean } | null>(null);
  const timer = useRef<number | undefined>(undefined);
  const notify = useCallback((text: string, error = false) => {
    if (timer.current !== undefined) window.clearTimeout(timer.current);
    setNotice({ text, error });
    timer.current = window.setTimeout(() => setNotice(null), error ? 7000 : 3500);
  }, []);
  useEffect(() => () => window.clearTimeout(timer.current), []);
  return <Toast.Provider value={notify}>
    {children}
    <div className="notice-container" aria-live="polite" aria-atomic="true">
      {notice && <div className={`notice ${notice.error ? 'notice-error' : ''}`}>
        {notice.error ? <Info size={18} /> : <Check size={18} />}
        <span>{notice.text}</span>
        <IconButton label={t('common.dismissMessage')} onClick={() => setNotice(null)}><X size={16} /></IconButton>
      </div>}
    </div>
  </Toast.Provider>;
}

export function useNotice() {
  const value = useContext(Toast);
  if (!value) throw new Error('Feedback is required');
  return value;
}
