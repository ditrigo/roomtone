import { useQuery } from '@tanstack/react-query';
import qr from 'qrcode-generator';
import { ArrowDownToLine, ArrowLeft, QrCode, Smartphone } from 'lucide-react';
import { useEffect, useState } from 'react';
import { ApiError, api, describe, type Schema } from '../api';
import { Brand, Button } from '../components/ui';
import { phoneAddressAvailable } from '../phone-address';
import { t } from '../i18n';

function QrImage({ value, label }: { value: string; label: string }) {
  const code = qr(0, 'M');
  code.addData(value);
  code.make();
  return <img className="phone-qr" src={code.createDataURL(6, 24)} alt={label} />;
}

function PairPhone({ username }: { username: string }) {
  const [invite, setInvite] = useState<Schema<'PairInvitation'> | null>(null);
  const [reauth, setReauth] = useState(false);
  const [digits, setDigits] = useState('');
  const [approved, setApproved] = useState(false);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState('');
  useEffect(() => {
    if (!invite) return;
    const timer = window.setTimeout(() => {
      setInvite(null);
      setMessage(approved ? '' : t('pairing.thisQrCodeExpiredCreateANew'));
    }, Math.max(0, invite.expiresAt - Date.now()));
    return () => clearTimeout(timer);
  }, [invite, approved]);

  async function act(action: () => Promise<void>) {
    setBusy(true);
    setMessage('');
    try { await action(); } catch (error) {
      if (error instanceof ApiError && error.code === 'pairing_signin_required') {
        setReauth(true);
        return;
      }
      if (error instanceof ApiError && error.status === 410) setInvite(null);
      setMessage(describe(error));
    } finally { setBusy(false); }
  }
  async function start() {
    const next = await api.startPairing(username);
    setDigits(''); setApproved(false); setInvite(next);
  }
  return <section className="phone-card" aria-labelledby="phone-pair-title">
    <h2 id="phone-pair-title">{t('pairing.signInWithQr')}</h2>
    <p>{t('pairing.connectAs', { username })}</p>
    {reauth ? <form className="phone-pair" onSubmit={(event) => {
      event.preventDefault();
      const form = event.currentTarget;
      const password = String(new FormData(form).get('password') ?? '');
      void act(async () => {
        await api.signIn({ username, password, device: t('common.webBrowser') });
        form.reset();
        setReauth(false);
        await start();
      });
    }}>
      <label htmlFor="pair-password">{t('pairing.confirmYourPasswordToEnableQrSign')}</label>
      <input id="pair-password" type="password" name="password" autoComplete="current-password" required maxLength={1024} />
      <Button type="submit" className="primary" disabled={busy}>{t('pairing.createSignInQrCode')}</Button>
    </form> : !invite ? <Button className="primary" disabled={busy} onClick={() => void act(start)}>{t('pairing.createSignInQrCode')}</Button> : approved ? <p role="status">
      {t('pairing.confirmedTapFinishSignInOnYour')}
    </p> : <form className="phone-pair" onSubmit={(event) => {
      event.preventDefault();
      void act(async () => { await api.confirmPairing({ id: invite.id, code: digits }); setApproved(true); });
    }}>
      <QrImage value={`${location.origin}/android#pair=${invite.id}`} label={t('pairing.oneTimeSignInQrCode')} />
      <p>{t('pairing.inRoomtoneOnYourPhoneSelectUse')}</p>
      <label htmlFor="phone-code">{t('pairing.sixDigitsOnYourPhone')}</label>
      <input id="phone-code" autoComplete="off" inputMode="numeric" pattern="[0-9]{6}" maxLength={6} required value={digits}
        onChange={(event) => setDigits(event.target.value.replace(/[^0-9]/g, ''))} />
      <Button className="primary" type="submit" disabled={busy || digits.length !== 6}>{t('pairing.confirmPhone')}</Button>
    </form>}
    {invite && <Button disabled={busy} onClick={() => void act(async () => {
      await api.cancelPairing(invite.id); setInvite(null);
    })}>{t('pairing.closeInvitation')}</Button>}
    {message && <p role="status">{message}</p>}
  </section>;
}

export function PhoneSetup() {
  const localAddress = !phoneAddressAvailable(location);
  const session = useQuery({ queryKey: ['android-page-session'], queryFn: ({ signal }) =>
    api.currentSession(signal).catch((error: unknown) => {
      if (error instanceof ApiError && error.status === 401) return null;
      throw error;
    }), retry: false });
  const version = import.meta.env.VITE_ANDROID_VERSION;
  const apk = import.meta.env.VITE_ANDROID_APK;
  const checksum = import.meta.env.VITE_ANDROID_SHA256;
  const available = Boolean(version && apk && /^[a-f0-9]{64}$/.test(checksum ?? ''));
  return <main className="phone-setup">
    <header className="phone-header">
      <a href="/" aria-label={t('common.roomtoneHome')}><Brand /></a>
      <a href="/" className="phone-back"><ArrowLeft size={16} />{t('pairing.backToLibrary')}</a>
    </header>
    <section className="phone-hero">
      <div>
        <h1>{t('pairing.roomtoneForAndroid')}</h1>
        <p>{t('pairing.listenOnYourPhoneSaveMusicOffline')}</p>
        {available
          ? <a className="button primary" href={apk}><ArrowDownToLine size={19} />{t('pairing.downloadSignedApk')} · {version}</a>
          : <p className="phone-unavailable">{t('pairing.anAndroidReleaseIsNotAvailableOn')}</p>}
      </div>
      <div className="phone-hero-device" aria-hidden="true"><Smartphone size={80} strokeWidth={1} /><QrCode size={24} strokeWidth={1.5} /></div>
    </section>
    <div className="phone-steps">
      {!localAddress && session.data ? <PairPhone key={session.data.user.name} username={session.data.user.name} /> :
        <section className="phone-card" aria-labelledby="phone-sign-in-title">
          <h2 id="phone-sign-in-title">{t('pairing.connectYourPhone')}</h2>
          {localAddress ? <p>{t('pairing.openThisPageAtTheNetworkHttps')}</p> :
          session.isPending ? <p role="status">{t('pairing.checkingYourSession')}</p> : session.error ?
          <p role="alert">{describe(session.error)}</p> : <>
            <p>{t('pairing.signInToRoomtoneToCreateA')}</p>
            <a className="button" href="/">{t('pairing.signInToRoomtone')}</a>
          </>}
        </section>}
      <section className="phone-card" aria-labelledby="phone-server-title">
        <h2 id="phone-server-title">{t('pairing.serverAddress')}</h2>
        {localAddress ? <p>{t('pairing.networkSetup')}</p> : <>
          <p>{t('pairing.useThisAddressWhenSigningInWith')}</p>
          <code className="phone-address">{location.origin}</code>
          <details><summary>{t('pairing.showAddressAsQrCode')}</summary>
            <QrImage value={location.origin} label={t('pairing.serverAddressQrCode')} />
          </details>
        </>}
      </section>
    </div>
    {available && <details className="phone-checksum"><summary>{t('pairing.verifyDownloadSha256')}</summary><code>{checksum}</code></details>}
  </main>;
}
