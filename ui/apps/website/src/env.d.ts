/// <reference types="astro/client" />
/// <reference types="unplugin-icons/types/react" />

interface ImportMetaEnv {
  readonly PUBLIC_SHELLHUB_DOMAIN?: string;
  readonly PUBLIC_SITE_ENV?: string;
}

interface ImportMeta {
  readonly env: ImportMetaEnv;
}
