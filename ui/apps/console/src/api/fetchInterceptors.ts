import { isSignInLanding, isTokenExpired } from "@/utils/authToken";
import { browserKeyScope, storedBrowserKey } from "@/utils/browserKey";
import { signInPathFrom } from "@/utils/navigation";
import {
  needsSignature,
  requestSignature,
  SIGNATURE_HEADER,
} from "@/utils/signedRequest";
import { client } from "../client/client.gen";
import { useAuthStore } from "../stores/authStore";
import { useConnectivityStore } from "../stores/connectivityStore";

class ExpiredTokenError extends Error {}

const GRACE_PERIOD_MS = 5000;
let downTimer: ReturnType<typeof setTimeout> | null = null;

function scheduleMarkDown() {
  if (downTimer) return;
  downTimer = setTimeout(() => {
    downTimer = null;
    useConnectivityStore.getState().markDown();
  }, GRACE_PERIOD_MS);
}

function cancelMarkDown() {
  if (downTimer) {
    clearTimeout(downTimer);
    downTimer = null;
  }
}

function isApiDown(status: number): boolean {
  return status === 502 || status === 503 || status === 504;
}

const BEARER = "Bearer ";

function sentToken(request: Request): string | null {
  const authorization = request.headers.get("Authorization");
  return authorization?.startsWith(BEARER)
    ? authorization.slice(BEARER.length)
    : null;
}

client.interceptors.request.use((request) => {
  const token = useAuthStore.getState().token;
  if (token) {
    if (isTokenExpired(token)) {
      if (!isSignInLanding(window.location.search)) {
        useAuthStore.getState().logout();
        window.location.href = signInPathFrom(
          window.location.pathname,
          window.location.search,
        );
      }
      throw new ExpiredTokenError("Token expired");
    }
    request.headers.set("Authorization", `${BEARER}${token}`);
  }
  return request;
});

client.interceptors.request.use(async (request) => {
  if (!needsSignature(request)) return request;
  const { userId, tenant } = useAuthStore.getState();
  const key =
    userId && tenant
      ? await storedBrowserKey(browserKeyScope(userId, tenant))
      : null;
  if (key) {
    request.headers.set(
      SIGNATURE_HEADER,
      await requestSignature(request, key, Date.now(), crypto.randomUUID()),
    );
  }
  return request;
});

client.interceptors.response.use((response, request) => {
  if (!isApiDown(response.status)) {
    cancelMarkDown();
    if (!useConnectivityStore.getState().apiReachable) {
      useConnectivityStore.getState().markUp();
    }
  }

  if (response.status === 401) {
    const mfaToken = response.headers.get("x-mfa-token");
    if (mfaToken) {
      useAuthStore.getState().setMfaToken(mfaToken);
    } else {
      const isSignInStep =
        response.url.includes("/api/login") ||
        response.url.includes("/api/user/mfa/auth") ||
        response.url.includes("/api/user/confirm_account") ||
        response.url.includes("/api/user/saml/token");
      const landing = isSignInLanding(window.location.search);
      const { isFromAbandonedSession, logout } = useAuthStore.getState();
      const abandoned = isFromAbandonedSession(sentToken(request));
      if (!isSignInStep && !landing && !abandoned) {
        logout();
        window.location.href = signInPathFrom(
          window.location.pathname,
          window.location.search,
        );
      }
    }
  } else if (isApiDown(response.status)) {
    scheduleMarkDown();
  }

  return response;
});

client.interceptors.error.use((error, response) => {
  if (!response) {
    if (!(error instanceof ExpiredTokenError)) scheduleMarkDown();
    return error;
  }

  const enriched = typeof error === "object" && error !== null ? error : {};
  (enriched as Record<string, unknown>).status = response.status;
  (enriched as Record<string, unknown>).headers = response.headers;
  return enriched;
});
