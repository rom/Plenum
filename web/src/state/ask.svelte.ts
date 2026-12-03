import { createAsker, type AskSlot } from '../lib/ask';

export type { AskOptions, AskTextOptions, PendingAsk } from '../lib/ask';

/** The question ConfirmHost shows; null when no dialog is open. */
export const asks = $state<AskSlot>({ current: null });

const asker = createAsker(asks);

/** Asks a yes/no question in a themed dialog; resolves true only when confirmed. */
export const ask = asker.ask;
/** Asks for a line of text; resolves the trimmed text, or null when cancelled or empty. */
export const askText = asker.askText;
/** Cancels the open question, if any. */
export const cancelAsk = asker.cancel;
