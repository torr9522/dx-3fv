import { useCallback, useEffect, useMemo, useState } from "react";

import {
  getBusinessHealthList,
  type BusinessHealthApiItem,
  type BusinessHealthType,
} from "@/api";

const REFRESH_INTERVAL_MS = 15_000;

export const useBusinessHealth = (businessType: BusinessHealthType) => {
  const [items, setItems] = useState<BusinessHealthApiItem[]>([]);

  const refresh = useCallback(async () => {
    const response = await getBusinessHealthList();
    if (response.code === 0) {
      setItems((response.data || []).filter((item) => item.businessType === businessType));
    }
  }, [businessType]);

  useEffect(() => {
    void refresh();
    const timer = window.setInterval(() => void refresh(), REFRESH_INTERVAL_MS);
    return () => window.clearInterval(timer);
  }, [refresh]);

  const byID = useMemo(
    () => new Map(items.map((item) => [item.businessId, item])),
    [items],
  );

  return { byID, refresh };
};
