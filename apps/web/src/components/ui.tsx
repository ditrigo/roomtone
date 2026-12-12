import { AudioLines, Disc3, Music2, RotateCcw, X } from 'lucide-react';
import { useId, useLayoutEffect, useRef, useState } from 'react';
import type { ButtonHTMLAttributes, ReactNode } from 'react';
import { api, describe } from '../api';
import { t } from '../i18n';

export function Brand() {
  return <span className="brand"><span className="brand-icon"><AudioLines size={23} strokeWidth={2.25} /></span>Roomtone</span>;
}

export function Button({ children, className = '', ...props }: ButtonHTMLAttributes<HTMLButtonElement>) {
  return <button type="button" {...props} className={`button ${className}`}>{children}</button>;
}

export function IconButton({ label, children, className = '', ...props }: ButtonHTMLAttributes<HTMLButtonElement> & { label: string }) {
  return <button type="button" aria-label={label} title={label} {...props} className={`icon-button ${className}`}>{children}</button>;
}

export function Artwork({ id, url, title = '', size = 320, className = '', eager = false }: {
  id?: string; url?: string; title?: string; size?: 96 | 320 | 640 | 960; className?: string; eager?: boolean;
}) {
  const [failedExternal, setFailedExternal] = useState('');
  const [failedLibrary, setFailedLibrary] = useState('');
  const librarySource = id ? api.artwork(id, size) : '';
  const externalSource = url && url !== failedExternal ? url : '';
  const source = externalSource || (librarySource !== failedLibrary ? librarySource : '');
  return (
    <div className={`artwork ${className}`}>
      <Disc3 className="artwork-fallback" size={28} aria-hidden="true" />
      {source && (
        <img key={source} src={source} alt={title} loading={eager ? 'eager' : 'lazy'} decoding="async"
          onError={() => (externalSource ? setFailedExternal(source) : setFailedLibrary(source))} />
      )}
    </div>
  );
}

export function PageTitle({ title, description, action }: { title: string; description?: string; action?: ReactNode }) {
  return <header className="page-heading">
    <div><h1>{title}</h1>{description && <p>{description}</p>}</div>
    {action}
  </header>;
}

export function Section({ title, action, children }: { title: string; action?: ReactNode; children: ReactNode }) {
  const id = useId();
  return <section className="section" aria-labelledby={id}>
    <div className="section-heading"><h2 id={id}>{title}</h2>{action}</div>
    {children}
  </section>;
}

export function Loading({ label = t('common.loadingYourLibrary'), cards = false }: { label?: string; cards?: boolean }) {
  return <div className="loading" role="status">
    <span className="sr-only">{label}</span>
    {cards ? <div aria-hidden="true" className="skeleton-grid">{Array.from({ length: 6 }, (_, i) => <div key={i} className="skeleton-tile" />)}</div>
      : <div className="spinner" aria-hidden="true" />}
  </div>;
}

export function State({ title, detail, action, icon = <Music2 size={22} /> }: {
  title: string; detail?: string; action?: ReactNode; icon?: ReactNode;
}) {
  return <div className="state">
    <div className="state-icon" aria-hidden="true">{icon}</div>
    <h2>{title}</h2>{detail && <p>{detail}</p>}{action}
  </div>;
}

export function Failure({ error, retry }: { error: unknown; retry?: () => void }) {
  return <div role="alert"><State title={t('common.somethingInterruptedTheConnection')} detail={describe(error)}
    icon={<RotateCcw size={21} />} action={retry && <Button onClick={retry}>{t('common.tryAgain')}</Button>} /></div>;
}

export function Modal({ title, onClose, children, className = '' }: {
  title: string; onClose: () => void; children: ReactNode; className?: string;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const id = useId();
  useLayoutEffect(() => {
    const el = dialog.current;
    const previous = document.activeElement;
    el?.showModal();
    return () => {
      el?.close();
      if (previous instanceof HTMLElement && previous.isConnected) previous.focus();
    };
  }, []);
  return <dialog ref={dialog} className={`dialog ${className}`} aria-labelledby={id} onCancel={(event) => {
    event.preventDefault();
    onClose();
  }} onClick={(event) => {
    if (event.target === event.currentTarget) onClose();
  }}>
    <div className="dialog-shell">
      <header className="dialog-heading"><h2 id={id}>{title}</h2><IconButton label={t('common.close')} onClick={onClose}><X size={20} /></IconButton></header>
      {children}
    </div>
  </dialog>;
}
