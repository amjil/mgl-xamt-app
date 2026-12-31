import { ref } from 'vue';

const STORAGE_KEY = 'xamt_use_builtin_ime';

const sharedUseBuiltinIme = ref(
  typeof localStorage !== 'undefined' ? localStorage.getItem(STORAGE_KEY) !== 'false' : true,
);

export function useImePreference() {
  function setBuiltinIme(next: boolean): void {
    sharedUseBuiltinIme.value = next;
    try {
      localStorage.setItem(STORAGE_KEY, String(next));
    } catch {
      // Ignore storage quota / private mode errors.
    }
  }

  function toggleBuiltinImePref(): boolean {
    const next = !sharedUseBuiltinIme.value;
    setBuiltinIme(next);
    return next;
  }

  return {
    useBuiltinIme: sharedUseBuiltinIme,
    setBuiltinIme,
    toggleBuiltinImePref,
  };
}

export interface CommittableIme {
  getState?: () => {
    enabled?: boolean;
    composing?: boolean;
    composition?: string;
  };
  core?: {
    commitCurrent?: (opts?: { addSpaceAfter?: boolean }) => Promise<void> | void;
    dismissComposition?: () => void;
    cancelComposition?: () => void;
  };
}

/** Commit any active Mongolian IME composition before submit/blur/search without inserting next-word predictions. */
export async function commitImeComposition(ime: CommittableIme | null | undefined): Promise<void> {
  if (!ime) return;
  const st = ime.getState?.();
  if (st?.enabled && (st.composition || st.composing)) {
    try {
      const pending = Promise.resolve(ime.core?.commitCurrent?.({ addSpaceAfter: false }));
      const after = ime.getState?.();
      if (after && !after.composition && !after.composing && ime.core?.cancelComposition) {
        // The word is already written; the rest of the promise only waits for
        // next-word predictions. cancelComposition invalidates that lookup
        // (dismissComposition is a no-op once the composition is cleared).
        pending.catch(() => {});
        ime.core.cancelComposition();
        return;
      }
      await pending;
    } catch {
      // Fall through to dismiss
    }
  }
  if (typeof ime.core?.dismissComposition === 'function') {
    ime.core.dismissComposition();
  } else {
    ime.core?.cancelComposition?.();
  }
}
