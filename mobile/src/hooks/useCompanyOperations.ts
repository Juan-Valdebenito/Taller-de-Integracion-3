import { useCallback, useEffect, useRef, useState } from 'react';

import { ApiError } from '../api/errors';
import { fetchCompanyBuses, fetchCompanyRoutes, type CompanyBus, type CompanyRoute } from '../api/companyApi';
import { useAuth } from '../auth/AuthContext';

export function useCompanyOperations() {
  const { user } = useAuth();
  const [buses, setBuses] = useState<CompanyBus[]>([]);
  const [routes, setRoutes] = useState<CompanyRoute[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const requestId = useRef(0);
  const role = user?.role;
  const companyId = user?.companyId;

  const refresh = useCallback(async () => {
    const id = ++requestId.current;
    if (role !== 'COMPANY' && role !== 'ADMIN') {
      setBuses([]);
      setRoutes([]);
      setError(null);
      setLoading(false);
      return;
    }
    if (role === 'COMPANY' && !companyId) {
      setBuses([]);
      setRoutes([]);
      setError('La cuenta no está asociada a una empresa. Contacta a un administrador.');
      setLoading(false);
      return;
    }
    setLoading(true);
    setError(null);
    try {
      const [allBuses, allRoutes] = await Promise.all([
        fetchCompanyBuses(companyId),
        fetchCompanyRoutes(),
      ]);
      if (id !== requestId.current) return;
      setBuses(companyId ? allBuses.filter((bus) => bus.companyId === companyId) : allBuses);
      setRoutes(companyId ? allRoutes.filter((route) => route.companyId === companyId) : allRoutes);
    } catch (cause) {
      if (id === requestId.current) setError(cause instanceof ApiError ? cause.message : 'No se pudo cargar la información de la empresa.');
    } finally {
      if (id === requestId.current) setLoading(false);
    }
  }, [companyId, role]);

  useEffect(() => {
    void Promise.resolve().then(refresh);
  }, [refresh]);

  return { buses, routes, loading, error, refresh };
}
