// Whether the help dialog is open, on which tab, and from where.
import type { HelpContext, HelpTab } from '../lib/help';

export const help = $state({
  open: false,
  /** True once the dialog's code was loaded; it then stays mounted. */
  loaded: false,
  tab: 'shortcuts' as HelpTab,
  context: 'app' as HelpContext,
  /** A heading to scroll to after opening a document tab. */
  anchor: '',
});

export function openHelp(o: { tab?: HelpTab; context?: HelpContext; anchor?: string } = {}) {
  help.tab = o.tab ?? help.tab;
  help.context = o.context ?? 'app';
  help.anchor = o.anchor ?? '';
  help.loaded = true;
  help.open = true;
}

export function toggleHelp(context: HelpContext) {
  if (help.open) help.open = false;
  else openHelp({ tab: 'shortcuts', context });
}
