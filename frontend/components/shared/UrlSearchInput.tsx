import {TextInput} from "@mantine/core";
import {IconSearch} from "@tabler/icons-react";
import {useEffect, useState} from "react";
import {useSearchParams} from "react-router-dom";

import type {ReactNode} from "react";

interface UrlSearchInputProps {
  placeholder: string;
  maxWidth?: number;
}

export const UrlSearchInput = ({placeholder, maxWidth}: UrlSearchInputProps): ReactNode => {
  const [params, setParams] = useSearchParams();
  const urlSearch = params.get("search") ?? "";
  const [search, setSearch] = useState(urlSearch);

  useEffect(() => {
    setSearch(urlSearch);
  }, [urlSearch]);

  useEffect(() => {
    if (search === urlSearch) {
      return;
    }

    const timeout = setTimeout(() => {
      const next = new URLSearchParams(params);
      next.delete("page");
      if (search) {
        next.set("search", search);
      } else {
        next.delete("search");
      }
      setParams(next);
    }, 300);

    return () => clearTimeout(timeout);
  }, [params, search, setParams, urlSearch]);

  return (
    <TextInput
      placeholder={placeholder}
      leftSection={<IconSearch size={16} />}
      value={search}
      onChange={(event) => setSearch(event.currentTarget.value)}
      style={{maxWidth}}
    />
  );
};
