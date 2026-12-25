/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly VITE_GATEWAY_URL?: string
  readonly VITE_APP_ID?: string
  readonly VITE_APP_SECRET?: string
  readonly VITE_APP_SIGN_KEY?: string
  readonly VITE_OPENAPI_ADMIN_SECRET?: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}
