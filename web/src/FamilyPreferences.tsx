import { createContext, useContext, useEffect, useRef, useState, type ReactNode } from 'react';
import { api } from './api';
import type { HouseMode } from './design/types';

export interface FamilyPreferences {
  idle_seconds: number;
  color_mode: HouseMode;
  backdate_days: number;
}

const defaults: FamilyPreferences = { idle_seconds: 300, color_mode: 'auto', backdate_days: 1 };
const FamilyPreferencesContext = createContext({ preferences: defaults, save: async (_next: FamilyPreferences) => {} });

export function FamilyPreferencesProvider({ children }: { children: ReactNode }) {
  const [preferences, setPreferences] = useState(defaults);
  const revision = useRef(0);
  useEffect(() => {
    let active = true;
    const refresh = () => {
      const request = ++revision.current;
      return api.family.preferences().then(value => {
        if (active && request === revision.current) {
          setPreferences(current => current.color_mode === value.color_mode && current.idle_seconds === value.idle_seconds &&
            current.backdate_days === value.backdate_days ? current : { ...defaults, ...value });
        }
      }).catch(() => {});
    };
    void refresh();
    const interval = window.setInterval(refresh, 30_000);
    window.addEventListener('focus', refresh);
    return () => { active = false; window.clearInterval(interval); window.removeEventListener('focus', refresh); };
  }, []);

  const save = async (next: FamilyPreferences) => {
    const saved = await api.family.savePreferences(next);
    revision.current++;
    setPreferences(saved);
  };
  return <FamilyPreferencesContext.Provider value={{ preferences, save }}>{children}</FamilyPreferencesContext.Provider>;
}

export const useFamilyPreferences = () => useContext(FamilyPreferencesContext);
