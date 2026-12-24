import { useEffect } from "react";
import { useQuery } from "@tanstack/react-query";
import { api } from "@/api/client";

export function useDocumentTitle(_page?: string) {
  const { data: serverInfo } = useQuery({
    queryKey: ["server-info"],
    queryFn: api.getServerInfo,
    staleTime: 30_000,
  });

  useEffect(() => {
    document.title = serverInfo?.siteTitle?.trim() || "Nosleep Torpedo Server";
  }, [serverInfo?.siteTitle]);
}
