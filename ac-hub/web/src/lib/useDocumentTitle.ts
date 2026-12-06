import { useEffect } from "react";
import { useQuery } from "@tanstack/react-query";
import { api } from "@/api/client";

export function useDocumentTitle(page?: string) {
  const { data: serverInfo } = useQuery({
    queryKey: ["server-info"],
    queryFn: api.getServerInfo,
    staleTime: 30_000,
  });

  useEffect(() => {
    const siteTitle = serverInfo?.siteTitle?.trim() || "AC Hub";
    const pageTitle = page?.trim();
    document.title = pageTitle ? `${pageTitle} · ${siteTitle}` : siteTitle;
  }, [page, serverInfo?.siteTitle]);
}
