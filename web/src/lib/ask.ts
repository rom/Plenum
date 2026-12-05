// In-app replacements for window.confirm and window.prompt. The browser's own
// dialogs ignore the theme, the language and the app's focus handling; these
// are rendered by ConfirmHost (mounted once in App) and resolve a promise.

export interface AskOptions {
  /** Dialog heading; defaults to "Are you sure?". */
  title?: string;
  /** Label of the confirming button. */
  confirm?: string;
  /** Destructive action: the button is red and focus starts on Cancel. */
  danger?: boolean;
}

export interface AskTextOptions extends AskOptions {
  /** Visible label of the text field. */
  label: string;
  /** Text the field starts with (selected, so typing replaces it). */
  value?: string;
}

export interface PendingAsk {
  id: number;
  message: string;
  opts: AskOptions;
  text?: { label: string; value?: string };
  /** Settles the question: true or the typed text to confirm, false or null to cancel. */
  resolve: (value: string | boolean | null) => void;
}

export interface AskSlot {
  current: PendingAsk | null;
}

export interface Asker {
  ask(message: string, opts?: AskOptions): Promise<boolean>;
  askText(message: string, opts: AskTextOptions): Promise<string | null>;
  /** Cancels the open question, if any. */
  cancel(): void;
}

/** Builds ask/askText around a slot the dialog component renders. */
export function createAsker(slot: AskSlot): Asker {
  let seq = 0;
  const cancelled = (p: PendingAsk) => (p.text ? null : false);

  function open(message: string, opts: AskOptions, text?: { label: string; value?: string }): Promise<string | boolean | null> {
    // A new question replaces one still open: the old one counts as cancelled.
    if (slot.current) slot.current.resolve(cancelled(slot.current));
    return new Promise((resolve) => {
      const id = ++seq;
      let done = false;
      slot.current = {
        id,
        message,
        opts,
        text,
        resolve: (v) => {
          if (done) return;
          done = true;
          if (slot.current?.id === id) slot.current = null;
          resolve(v);
        },
      };
    });
  }

  return {
    ask: (message, opts = {}) => open(message, opts).then((v) => v === true),
    askText: (message, opts) =>
      open(message, opts, { label: opts.label, value: opts.value }).then((v) => (typeof v === 'string' && v.trim() ? v.trim() : null)),
    cancel() {
      if (slot.current) slot.current.resolve(cancelled(slot.current));
    },
  };
}
