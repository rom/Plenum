import { getContext, setContext } from 'svelte';
import { t } from './i18n.svelte';

// Whether join QR codes here may be enlarged (lib/qrzoom.ts). Presenter and
// administrator views declare it with provideQRZoom(); the participants'
// views (the phone, embeds, shared results) do not, so their QR codes stay
// plain images. The labels are the presenter's controls and stay in the
// presenter's interface language, also on the big screen.

export interface QRZoomLabels {
  /** The clickable QR code's accessible name and tooltip. */
  show: string;
  /** The overlay's accessible name. */
  title: string;
  /** The close button. */
  close: string;
}

const KEY = Symbol('plenum.qrZoom');

/** Lets join QR codes below this component open the enlarged view. Call during component initialisation. */
export function provideQRZoom(): void {
  setContext<() => QRZoomLabels>(KEY, () => ({ show: t('qrzoom.show'), title: t('qrzoom.title'), close: t('common.close') }));
}

/** The labels when QR codes may be enlarged here, else null. Call during component initialisation. */
export function qrZoom(): (() => QRZoomLabels) | null {
  return getContext<(() => QRZoomLabels) | undefined>(KEY) ?? null;
}
