import { act, renderHook, screen, waitFor } from '@testing-library/react-native';
import * as SecureStore from 'expo-secure-store';
import { Text } from 'react-native';

import { getTokens, saveTokens } from '../../storage/tokenStorage';
import { bodyOf, fakeResponse, installFetchMock, type FetchMock } from '../../test-utils/http';
import { mockAppState } from '../../test-utils/appState';
import { accessTokenExpiringIn } from '../../test-utils/jwt';
import { AuthProvider, useAuth, type AuthContextValue } from '../AuthContext';

// Cadena completa al abrir la app: AuthProvider → authApi.restoreSession →
// interceptor → fetch (simulado como backend-go). Solo fetch es falso.

const mockStore = SecureStore as unknown as { __reset: () => void };
const user = { id: 'u1', name: 'Ana', email: 'ana@correo.cl', role: 'PASSENGER' };
const OLD_TOKENS = { accessToken: 'access-1', refreshToken: 'refresh-1' };
let fetchMock: FetchMock;

let auth: { current: AuthContextValue };
function Probe() {
  const { status } = useAuth();
  return <Text>{`estado:${status}`}</Text>;
}

async function openApp() {
  const { result } = await renderHook(() => useAuth(), {
    wrapper: ({ children }) => (
      <AuthProvider>
        <Probe />
        {children}
      </AuthProvider>
    ),
  });
  auth = result;
}

beforeEach(async () => {
  mockStore.__reset();
  fetchMock = installFetchMock();
  await saveTokens(OLD_TOKENS);
});

describe('abrir la app con el access token vencido', () => {
  it('si el refresh da 503, muestra el aviso, conserva los tokens y el reintento entra solo', async () => {
    fetchMock
      .mockResolvedValueOnce(fakeResponse({ status: 401, body: { error: 'Token expirado' } }))
      .mockResolvedValueOnce(
        fakeResponse({ status: 503, body: { error: 'No se pudo verificar el estado del token, intenta nuevamente' } }),
      );
    await openApp();

    expect(await screen.findByText('estado:signedOut')).toBeTruthy();
    expect(auth.current.restoreError).toBe('No se pudo verificar el estado del token, intenta nuevamente');
    await expect(getTokens()).resolves.toEqual(OLD_TOKENS);

    // El backend vuelve: el botón "Reintentar conexión" llama a retryRestore.
    fetchMock
      .mockResolvedValueOnce(fakeResponse({ status: 401 }))
      .mockResolvedValueOnce(fakeResponse({ body: { accessToken: 'access-2', refreshToken: 'refresh-2', user } }))
      .mockResolvedValueOnce(fakeResponse({ body: user }));
    await act(() => auth.current.retryRestore());

    expect(screen.getByText('estado:signedIn')).toBeTruthy();
    expect(auth.current.user).toEqual(user);
    expect(auth.current.restoreError).toBeNull();
    expect(bodyOf(fetchMock, 3)).toEqual({ refreshToken: 'refresh-1' });
    await expect(getTokens()).resolves.toEqual({ accessToken: 'access-2', refreshToken: 'refresh-2' });
  });

  it('si el refresh da 401, queda sin sesión, sin aviso de error y sin tokens', async () => {
    fetchMock
      .mockResolvedValueOnce(fakeResponse({ status: 401 }))
      .mockResolvedValueOnce(fakeResponse({ status: 401, body: { error: 'Refresh token ya utilizado o revocado' } }));
    await openApp();

    expect(await screen.findByText('estado:signedOut')).toBeTruthy();
    // Sesión inválida no es un error de conexión: se muestra el login normal.
    expect(auth.current.restoreError).toBeNull();
    await expect(getTokens()).resolves.toBeNull();
  });
});

describe('volver a la app con la sesión iniciada', () => {
  it('si el access token está por vencer, lo renueva en segundo plano', async () => {
    const appState = mockAppState();
    try {
      // Al abrir la app al token le quedan 15 min: entra sin renovar.
      await saveTokens({ accessToken: accessTokenExpiringIn(15 * 60), refreshToken: 'refresh-1' });
      fetchMock.mockResolvedValueOnce(fakeResponse({ body: user }));
      await openApp();
      expect(await screen.findByText('estado:signedIn')).toBeTruthy();
      expect(fetchMock).toHaveBeenCalledTimes(1);

      // La app quedó en segundo plano y al volver le quedan 30 s.
      await saveTokens({ accessToken: accessTokenExpiringIn(30), refreshToken: 'refresh-1' });
      fetchMock.mockResolvedValueOnce(fakeResponse({ body: { accessToken: 'access-2', refreshToken: 'refresh-2', user } }));
      await act(async () => appState.emit('active'));

      await waitFor(async () => expect(await getTokens()).toEqual({ accessToken: 'access-2', refreshToken: 'refresh-2' }));
      expect(fetchMock.mock.calls[1][0]).toMatch(/\/auth\/refresh$/);
      expect(bodyOf(fetchMock, 1)).toEqual({ refreshToken: 'refresh-1' });
      expect(screen.getByText('estado:signedIn')).toBeTruthy();
    } finally {
      appState.restore();
    }
  });
});
