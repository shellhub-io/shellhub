/// <reference types="astro/client" />

interface ImportMetaEnv {
  readonly PUBLIC_DOCS_CHANNEL?: "stable" | (string & Record<never, never>);
  readonly PUBLIC_SHELLHUB_VERSION?: string;
  readonly PUBLIC_SHELLHUB_DOMAIN?: string;
}

interface ImportMeta {
  readonly env: ImportMetaEnv;
}
