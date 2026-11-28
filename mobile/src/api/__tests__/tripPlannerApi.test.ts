import * as SecureStore from 'expo-secure-store';

import { saveTokens } from '../../storage/tokenStorage';
import { fakeResponse, installFetchMock, type FetchMock } from '../../test-utils/http';
import { fetchWeatherTelemetry } from '../tripPlannerApi';

const mockStore = SecureStore as unknown as { __reset: () => void };
let fetchMock: FetchMock;

beforeEach(async () => {
  mockStore.__reset();
  fetchMock = installFetchMock();
  await saveTokens({ accessToken: 'access-1', refreshToken: 'refresh-1' });
});

describe('fetchWeatherTelemetry', () => {
  it('consulta el endpoint público de clima del mapa', async () => {
    fetchMock.mockResolvedValueOnce(fakeResponse({ body: { data: [] } }));

    await expect(fetchWeatherTelemetry()).resolves.toEqual([]);

    const url = new URL(fetchMock.mock.calls[0][0]);
    expect(url.pathname).toMatch(/\/mapinfo\/climate\/telemetry$/);
    expect(url.searchParams.get('limit')).toBe('20');
    expect(Date.parse(url.searchParams.get('to') ?? '') - Date.parse(url.searchParams.get('from') ?? '')).toBe(60 * 60 * 1000);
  });
});
