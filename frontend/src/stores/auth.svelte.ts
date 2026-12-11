import type { Provider } from "@bindings/domain/models.js";
import { PracticeConfigService, AuditService } from "@bindings/services/index.js";

function createAuthStore() {
  let currentStaffId = $state<string | null>(null);
  let currentStaff = $state<Provider | null>(null);
  let sessionToken = $state<string>("");

  // A stored session is only trusted once the backend confirms it, so the app never renders
  // behind a token that has expired or belongs to a provider who was since deactivated.
  let restoring = $state(false);
  if (typeof window !== "undefined") {
    const storedId = sessionStorage.getItem("currentStaffId");
    const storedToken = sessionStorage.getItem("sessionToken");
    if (storedId && storedToken) {
      restoring = true;
      restoreSession(storedId, storedToken).finally(() => (restoring = false));
    }
  }

  async function restoreSession(id: string, token: string) {
    try {
      const providers = await PracticeConfigService.ListProviders();
      const provider = (providers as Provider[])?.find((p) => p.id === id && p.is_active);
      const sessionUser = provider ? await AuditService.GetSessionUser(token) : null;
      // A sign-in that completed while this was in flight wins.
      if (sessionToken) return;
      if (provider && sessionUser?.id === provider.id) {
        currentStaffId = id;
        currentStaff = provider;
        sessionToken = token;
        return;
      }
    } catch (e) {
      // The backend could not be asked, which says nothing about the session: keep it stored
      // so the next load can retry, and show sign-in meanwhile.
      console.error("Failed to restore staff session:", e);
      return;
    }
    sessionStorage.removeItem("currentStaffId");
    sessionStorage.removeItem("sessionToken");
    AuditService.DestroySession(token).catch(console.error);
  }

  async function login(provider: Provider, pin: string) {
    const token = await AuditService.CreateSession(provider.id, pin);
    commitSession(provider, token);
  }

  function commitSession(provider: Provider, token: string) {
    // A stored session whose restore could not reach the backend is replaced here too.
    const storedToken =
      typeof window !== "undefined" ? sessionStorage.getItem("sessionToken") : null;
    const oldToken = sessionToken || storedToken;
    currentStaffId = provider.id;
    currentStaff = provider;
    sessionToken = token;
    if (typeof window !== "undefined") {
      sessionStorage.setItem("currentStaffId", provider.id);
      sessionStorage.setItem("sessionToken", token);
    }
    if (oldToken && oldToken !== token) {
      AuditService.DestroySession(oldToken).catch(console.error);
    }
  }

  function logout() {
    const oldToken = sessionToken;
    currentStaffId = null;
    currentStaff = null;
    sessionToken = "";
    if (typeof window !== "undefined") {
      sessionStorage.removeItem("currentStaffId");
      sessionStorage.removeItem("sessionToken");
    }
    if (oldToken) {
      AuditService.DestroySession(oldToken).catch(console.error);
    }
  }

  return {
    get currentStaffId() {
      return currentStaffId;
    },
    get currentStaff() {
      return currentStaff;
    },
    get token() {
      return sessionToken;
    },
    get restoring() {
      return restoring;
    },
    login,
    commitSession,
    logout,
  };
}

export const auth = createAuthStore();
