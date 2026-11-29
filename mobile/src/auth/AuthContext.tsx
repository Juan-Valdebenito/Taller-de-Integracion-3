/**
 * Estado de sesión de la app.
 *
 * - Al montar, recupera la sesión guardada en SecureStore (restoreSession).
 * - signIn / signUp guardan los tokens cifrados y dejan al usuario dentro.
 * - signOut revoca los tokens en el servidor y los borra del dispositivo.
 * - Si la API no puede renovar los tokens (sesión expirada), vuelve a "signedOut".
 * - Al volver la app a primer plano con sesión, renueva el access token si está
 *   por vencer (renewIfExpiringSoon).
 */
import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react';
import { AppState } from 'react-native';

import * as authApi from '../api/authApi';
import { ApiError } from '../api/errors';
import { renewIfExpiringSoon, setSessionExpiredHandler } from '../api/interceptor';
import { stopBackgroundTracking } from '../company/backgroundTracking';
import { unregisterPushBeforeSignOut } from '../notifications/pushRegistration';
import type { AuthUser, LoginInput, RegisterInput } from './types';

export type AuthStatus = 'loading' | 'signedOut' | 'signedIn';

export interface AuthContextValue {
  status: AuthStatus;
  user: AuthUser | null;
  /** Error al recuperar la sesión al abrir la app (ej. sin conexión). */
  restoreError: string | null;
  /**
   * Segundos que pidió esperar backend-go (429) antes de reintentar la
   * recuperación de la sesión; null si no hay que esperar.
   */
  restoreRetryAfter: number | null;
  /**
   * Aviso tras cerrar sesión si el servidor no confirmó que los tokens quedaron
   * en la lista negra (se muestra en el login). Se limpia al volver a entrar.
   */
  signOutNotice: string | null;
  signIn: (input: LoginInput) => Promise<void>;
  signUp: (input: RegisterInput) => Promise<void>;
  /** Envía los tokens a la lista negra del backend y cierra la sesión local. */
  signOut: () => Promise<void>;
  retryRestore: () => Promise<void>;
  /** Vuelve a pedir los datos del usuario al servidor (GET /auth/me). */
  refreshUser: () => Promise<void>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [status, setStatus] = useState<AuthStatus>('loading');
  const [user, setUser] = useState<AuthUser | null>(null);
  const [restoreError, setRestoreError] = useState<string | null>(null);
  const [restoreRetryAfter, setRestoreRetryAfter] = useState<number | null>(null);
  const [signOutNotice, setSignOutNotice] = useState<string | null>(null);

  const clearRestoreError = useCallback(() => {
    setRestoreError(null);
    setRestoreRetryAfter(null);
  }, []);

  const restoreSession = useCallback(async () => {
    try {
      const restored = await authApi.restoreSession();
      setUser(restored);
      setStatus(restored ? 'signedIn' : 'signedOut');
    } catch (error) {
      // Falla pasajera (sin conexión, 429, 5xx): los tokens se conservan y se
      // puede reintentar; con 429, después de la espera que pide el servidor.
      setUser(null);
      setStatus('signedOut');
      setRestoreError(error instanceof ApiError ? error.message : 'No se pudo recuperar la sesión.');
      setRestoreRetryAfter(error instanceof ApiError && error.status === 429 ? (error.retryAfter ?? 60) : null);
    }
  }, []);

  const retryRestore = useCallback(async () => {
    setStatus('loading');
    clearRestoreError();
    await restoreSession();
  }, [clearRestoreError, restoreSession]);

  useEffect(() => {
    setSessionExpiredHandler(() => {
      setUser(null);
      setStatus('signedOut');
    });
    void Promise.resolve().then(restoreSession);
    return () => setSessionExpiredHandler(null);
  }, [restoreSession]);

  // Al volver a primer plano con la sesión iniciada, renueva el access token si
  // está por vencer: dura ~15 min y la app pudo quedar mucho rato en segundo
  // plano. Así la primera solicitud no espera el refresh. Nunca lanza.
  useEffect(() => {
    if (status !== 'signedIn') {
      return;
    }
    const subscription = AppState.addEventListener('change', (state) => {
      if (state === 'active') {
        void renewIfExpiringSoon();
      }
    });
    return () => subscription.remove();
  }, [status]);

  const signIn = useCallback(async (input: LoginInput) => {
    const signedInUser = await authApi.login(input);
    clearRestoreError();
    setSignOutNotice(null);
    setUser(signedInUser);
    setStatus('signedIn');
  }, [clearRestoreError]);

  const signUp = useCallback(async (input: RegisterInput) => {
    const newUser = await authApi.register(input);
    clearRestoreError();
    setSignOutNotice(null);
    setUser(newUser);
    setStatus('signedIn');
  }, [clearRestoreError]);

  const signOut = useCallback(async () => {
    // Con la sesión todavía válida: que no lleguen más avisos de esta cuenta al teléfono.
    await unregisterPushBeforeSignOut();
    // Si quedó un recorrido enviando la ubicación, se detiene.
    await stopBackgroundTracking();
    const { serverConfirmed } = await authApi.logout();
    clearRestoreError();
    setSignOutNotice(
      serverConfirmed
        ? null
        : 'Cerraste sesión en este dispositivo, pero no se pudo confirmar con el servidor (¿sin conexión?). ' +
            'Tu sesión anterior dejará de ser válida cuando expire.',
    );
    setUser(null);
    setStatus('signedOut');
  }, [clearRestoreError]);

  const refreshUser = useCallback(async () => {
    // Si la sesión ya no es válida, el cliente avisa con onSessionExpired.
    const current = await authApi.getCurrentUser();
    setUser(current);
  }, []);

  const value = useMemo<AuthContextValue>(
    () => ({
      status,
      user,
      restoreError,
      restoreRetryAfter,
      signOutNotice,
      signIn,
      signUp,
      signOut,
      retryRestore,
      refreshUser,
    }),
    [status, user, restoreError, restoreRetryAfter, signOutNotice, signIn, signUp, signOut, retryRestore, refreshUser],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const context = useContext(AuthContext);
  if (!context) {
    throw new Error('useAuth debe usarse dentro de <AuthProvider>');
  }
  return context;
}
