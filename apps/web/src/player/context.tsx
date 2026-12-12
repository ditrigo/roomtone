import { createContext, useContext, useEffect, useState, useSyncExternalStore } from 'react';
import type { ReactNode } from 'react';
import { Player } from './player';

const Context = createContext<Player | null>(null);

export function PlayerProvider({ username, children }: { username: string; children: ReactNode }) {
  const [player] = useState(() => new Player(username));
  useEffect(() => player.connect(), [player]);
  return <Context.Provider value={player}>{children}</Context.Provider>;
}

export function usePlayer() {
  const player = useContext(Context);
  if (!player) throw new Error('PlayerProvider is required');
  return player;
}

export function usePlayback() {
  const player = usePlayer();
  return useSyncExternalStore(player.subscribe, player.getSnapshot);
}

export function useCurrentTrackID() {
  const player = usePlayer();
  return useSyncExternalStore(player.subscribe, player.getTrackID);
}
