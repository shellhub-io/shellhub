import { lazy, Suspense } from "react";
import { Routes, Route, Navigate, Outlet } from "react-router-dom";
import { features } from "@/edition";
import InterfaceLayout from "./components/layout/InterfaceLayout";
import { getConfig } from "./env";
import Login from "./pages/Login";
import Setup from "./pages/Setup";

const MfaLogin = lazy(() => import("./pages/MfaLogin"));
const MfaRecover = lazy(() => import("./pages/MfaRecover"));
const MfaResetRequest = lazy(() => import("./pages/MfaResetRequest"));
const MfaResetVerify = lazy(() => import("./pages/MfaResetVerify"));
const MfaResetComplete = lazy(() => import("./pages/MfaResetComplete"));
import AdminRoute from "./components/common/AdminRoute";
import ByInterface from "./components/common/ByInterface";
import ConnectivityGuard from "./components/common/ConnectivityGuard";
import EnterpriseAdminRouteGuard from "./components/common/EnterpriseAdminRouteGuard";
import FeatureGate from "./components/common/FeatureGate";
import IdentityAccessGuard from "./components/common/IdentityAccessGuard";
import LegacyAccessGuard from "./components/common/LegacyAccessGuard";
import LicenseGuard from "./components/common/LicenseGuard";
import NamespaceGuard from "./components/common/NamespaceGuard";
import ProtectedRoute from "./components/common/ProtectedRoute";
import SetupGuard from "./components/common/SetupGuard";
import SignUpGuard from "./components/common/SignUpGuard";
import FirstRunGate from "./components/firstRun/FirstRunGate";
import OnboardingSurveyGate from "./components/firstRun/OnboardingSurveyGate";
import AuthLayout from "./components/layout/AuthLayout";
import SignOutHost from "./components/layout/SignOutHost";
import {
  ADMIN_AUTHENTICATION_PATH,
  ADMIN_TELEMETRY_PATH,
  ADMIN_INSTANCE_PATH,
  ADMIN_UNAUTHORIZED_PATH,
} from "./utils/adminRoute";

const SignUp = lazy(() => import("./pages/SignUp"));
const SsoReauthComplete = lazy(() => import("./pages/SsoReauthComplete"));
const SsoLink = lazy(() => import("./pages/SsoLink"));
const AuthorizeClient = lazy(() => import("./pages/AuthorizeClient"));
const CliDone = lazy(() => import("./pages/cli/CliDone"));
const ConfirmAccount = lazy(() => import("./pages/ConfirmAccount"));
const Dashboard = lazy(() => import("./pages/Dashboard"));
const Devices = lazy(() => import("./pages/devices"));
const DeviceMap = lazy(() => import("./pages/device-map/DeviceMap"));
const PendingDevices = lazy(() => import("./pages/devices/PendingDevices"));
const Containers = lazy(() => import("./pages/containers"));
const ContainerDetails = lazy(() => import("./pages/ContainerDetails"));
const Sessions = lazy(() => import("./pages/sessions"));
const SessionDetails = lazy(() => import("./pages/SessionDetails"));
const NotFound = lazy(() => import("./pages/NotFound"));
const PublicKeys = lazy(() => import("./pages/public-keys"));
const AccessPolicies = lazy(() => import("./pages/access-policies"));
const SSHIdentities = lazy(() => import("./pages/ssh-identities"));
const DeviceDetails = lazy(() => import("./pages/DeviceDetails"));
const AddDevice = lazy(() => import("./pages/add-device"));
const AddInteractive = lazy(() => import("./pages/add-device/Interactive"));
const AddFleet = lazy(() => import("./pages/add-device/Fleet"));
const Install = lazy(() => import("./pages/install"));
const SSHApproval = lazy(() => import("./pages/SSHApproval"));
const FriendlyHome = lazy(() => import("./pages/friendly/Home"));
const FriendlyDeviceMap = lazy(() => import("./pages/friendly/DeviceMap"));
const FriendlyDevices = lazy(() => import("./pages/friendly/Devices"));
const FriendlyAi = lazy(() => import("./pages/friendly/Ai"));
const FriendlyDeviceSettings = lazy(
  () => import("./pages/friendly/DeviceSettings"),
);
const FriendlyRemoteAccess = lazy(
  () => import("./pages/friendly/RemoteAccess"),
);
const FriendlyTeam = lazy(() => import("./pages/friendly/Team"));
const FriendlyPendingDevices = lazy(
  () => import("./pages/friendly/PendingDevices"),
);
const FriendlyDevice = lazy(() => import("./pages/friendly/Device"));
const FriendlyAddDevice = lazy(() => import("./pages/friendly/AddDevice"));
const FriendlyAddFleet = lazy(() => import("./pages/friendly/AddFleet"));
const FriendlyMissions = lazy(() => import("./pages/friendly/Missions"));
const FriendlyPolicy = lazy(() => import("./pages/friendly/Policy"));
const FriendlyContainers = lazy(() => import("./pages/friendly/Containers"));
const FriendlyContainer = lazy(() => import("./pages/friendly/Container"));
const Mcp = lazy(() => import("./pages/mcp"));
const Team = lazy(() => import("./pages/team"));
const ProvisioningKeyHistory = lazy(
  () => import("./pages/provisioning-keys/ProvisioningKeyHistoryPage"),
);
const FirewallRules = lazy(() => import("./pages/firewall-rules"));
const WebEndpoints = lazy(() => import("./pages/WebEndpoints"));
const SettingsLayout = lazy(() => import("./pages/settings/SettingsLayout"));
const GeneralSettings = lazy(() => import("./pages/settings/GeneralSettings"));
const SshSettings = lazy(() => import("./pages/settings/SshSettings"));
const BillingSettings = lazy(() => import("./pages/settings/BillingSettings"));
const AccountLayout = lazy(() => import("./pages/account/AccountLayout"));
const AccountProfile = lazy(() => import("./pages/account/AccountProfile"));
const AccountSecurity = lazy(() => import("./pages/account/AccountSecurity"));
const AccountConnectedApps = lazy(
  () => import("./pages/account/AccountConnectedApps"),
);
const PreferencesLayout = lazy(
  () => import("./pages/preferences/PreferencesLayout"),
);
const AppearancePreferences = lazy(
  () => import("./pages/preferences/AppearancePreferences"),
);
const TerminalPreferences = lazy(
  () => import("./pages/preferences/TerminalPreferences"),
);
const RecordingsPreferences = lazy(
  () => import("./pages/preferences/RecordingsPreferences"),
);
const BrowserIdentityPreferences = lazy(
  () => import("./pages/preferences/BrowserIdentityPreferences"),
);
const RecentDevicesPreferences = lazy(
  () => import("./pages/preferences/RecentDevicesPreferences"),
);
const AccountDangerZone = lazy(
  () => import("./pages/account/AccountDangerZone"),
);
const LegacyProfileRedirect = lazy(
  () => import("./pages/account/LegacyProfileRedirect"),
);
const ForgotPassword = lazy(() => import("./pages/ForgotPassword"));
const UpdatePassword = lazy(() => import("./pages/UpdatePassword"));
const ConfirmEmail = lazy(() => import("./pages/ConfirmEmail"));
const AcceptInvite = lazy(() => import("./pages/AcceptInvite"));
const AcceptDevice = lazy(() => import("./pages/AcceptDevice"));
const SecureVault = lazy(() => import("./pages/secure-vault"));
const AdminInstance = lazy(() => import("./pages/admin/Instance"));
const AdminLicense = lazy(() => import("./pages/admin/License"));
const AdminUnauthorized = lazy(() => import("./pages/admin/Unauthorized"));
const AdminUsers = lazy(() => import("./pages/admin/users"));
const AdminUserDetails = lazy(() => import("./pages/admin/users/UserDetails"));
const AdminNamespaces = lazy(() => import("./pages/admin/namespaces"));
const AdminNamespaceDetails = lazy(
  () => import("./pages/admin/namespaces/NamespaceDetails"),
);
const AdminInstanceApiKeys = lazy(
  () => import("./pages/admin/instance-api-keys/InstanceApiKeys"),
);

const AdminAuthentication = lazy(
  () => import("./pages/admin/settings/Authentication"),
);

const AdminTelemetry = lazy(() => import("./pages/admin/settings/Telemetry"));

/**
 * Every route of the console. The nesting is the order of the checks, read outside in: connectivity,
 * then setup, then authentication, then a namespace, then the layout. A page added inside a
 * guard inherits it, which is why a new route belongs in the group that matches what it needs
 * rather than at the top. The sign-out dialog sits beside them, for a sign-out started from any
 * page, signed-in or not.
 */
export default function App() {
  return (
    <Suspense>
      <Routes>
        <Route path="/sso-reauth" element={<SsoReauthComplete />} />
        <Route element={<ConnectivityGuard />}>
          <Route element={<SetupGuard />}>
            <Route path="/setup" element={<Setup />} />
            <Route element={<AuthLayout />}>
              <Route path="/login" element={<Login />} />
              <Route path="/mfa-login" element={<MfaLogin />} />
              <Route path="/mfa-recover" element={<MfaRecover />} />
              <Route path="/mfa-reset-request" element={<MfaResetRequest />} />
              <Route path="/mfa-reset-verify" element={<MfaResetVerify />} />
              <Route path="/reset-mfa" element={<MfaResetComplete />} />
              <Route element={<SignUpGuard />}>
                <Route path="/sign-up" element={<SignUp />} />
                <Route path="/confirm-account" element={<ConfirmAccount />} />
                <Route
                  path="/validation-account"
                  element={<Navigate to="/login" replace />}
                />
              </Route>
              {features().selfService && (
                <>
                  <Route path="/forgot-password" element={<ForgotPassword />} />
                  <Route path="/update-password" element={<UpdatePassword />} />
                  <Route path="/confirm-email" element={<ConfirmEmail />} />
                </>
              )}
              <Route path="/accept-invite" element={<AcceptInvite />} />
              <Route path="/cli/done" element={<CliDone />} />
            </Route>
            <Route element={<AuthLayout width="2xl" />}>
              <Route path="/accept-device" element={<AcceptDevice />} />
              <Route path="/install" element={<Install />} />
            </Route>
            <Route element={<ProtectedRoute />}>
              <Route element={<AuthLayout />}>
                <Route path="/sso-link" element={<SsoLink />} />
                <Route path="/authorize/:id" element={<AuthorizeClient />} />
              </Route>
              <Route element={<OnboardingSurveyGate />}>
                <Route path="/profile/*" element={<LegacyProfileRedirect />} />
                <Route
                  path="/account/appearance"
                  element={<Navigate to="/preferences/appearance" replace />}
                />
                <Route element={<NamespaceGuard />}>
                  <Route element={<FirstRunGate />}>
                    <Route element={<InterfaceLayout />}>
                      <Route
                        path={ADMIN_UNAUTHORIZED_PATH}
                        element={<AdminUnauthorized />}
                      />
                      <Route element={<AdminRoute />}>
                        <Route element={<EnterpriseAdminRouteGuard />}>
                          <Route
                            path="/admin/license"
                            element={<AdminLicense />}
                          />
                        </Route>
                        <Route
                          path={ADMIN_TELEMETRY_PATH}
                          element={<AdminTelemetry />}
                        />
                        <Route element={<LicenseGuard />}>
                          <Route
                            path="/admin"
                            element={
                              <Navigate to={ADMIN_INSTANCE_PATH} replace />
                            }
                          />
                          <Route
                            path={ADMIN_INSTANCE_PATH}
                            element={<AdminInstance />}
                          />
                          <Route path="/admin/users" element={<AdminUsers />} />
                          <Route
                            path="/admin/users/:id"
                            element={<AdminUserDetails />}
                          />
                          <Route
                            path="/admin/namespaces"
                            element={<AdminNamespaces />}
                          />
                          <Route
                            path="/admin/namespaces/:id"
                            element={<AdminNamespaceDetails />}
                          />
                          <Route
                            path="/admin/instance-api-keys"
                            element={<AdminInstanceApiKeys />}
                          />
                          <Route element={<EnterpriseAdminRouteGuard />}>
                            <Route
                              path={ADMIN_AUTHENTICATION_PATH}
                              element={<AdminAuthentication />}
                            />
                          </Route>
                        </Route>
                      </Route>
                      <Route
                        path="/"
                        element={<Navigate to="/dashboard" replace />}
                      />
                      <Route
                        path="/missions"
                        element={
                          <ByInterface
                            classic={<Navigate to="/dashboard" replace />}
                            friendly={<FriendlyMissions />}
                          />
                        }
                      />
                      <Route
                        path="/dashboard"
                        element={
                          <ByInterface
                            classic={<Dashboard />}
                            friendly={<FriendlyHome />}
                          />
                        }
                      />
                      <Route
                        path="/devices"
                        element={
                          <ByInterface
                            classic={<Devices />}
                            friendly={<FriendlyDevices />}
                          />
                        }
                      />
                      <Route
                        path="/dashboard/map"
                        element={
                          <ByInterface
                            classic={<DeviceMap />}
                            friendly={<FriendlyDeviceMap />}
                          />
                        }
                      />
                      <Route
                        path="/devices/pending"
                        element={
                          <ByInterface
                            classic={<PendingDevices />}
                            friendly={<FriendlyPendingDevices />}
                          />
                        }
                      />
                      <Route
                        path="/devices/add"
                        element={
                          <ByInterface
                            classic={<AddDevice />}
                            friendly={<Outlet />}
                          />
                        }
                      >
                        <Route
                          index
                          element={
                            <ByInterface
                              classic={<AddInteractive />}
                              friendly={<FriendlyAddDevice />}
                            />
                          }
                        />
                        <Route element={<IdentityAccessGuard />}>
                          <Route
                            path="fleet"
                            element={
                              <ByInterface
                                classic={<AddFleet />}
                                friendly={<FriendlyAddFleet />}
                              />
                            }
                          />
                        </Route>
                      </Route>
                      <Route
                        path="/devices/add/fleet/:id/activity"
                        element={<ProvisioningKeyHistory />}
                      />
                      <Route
                        path="/devices/:uid"
                        element={
                          <ByInterface
                            classic={<DeviceDetails />}
                            friendly={<FriendlyDevice />}
                          />
                        }
                      />
                      <Route
                        path="/containers"
                        element={
                          <ByInterface
                            classic={<Containers />}
                            friendly={<FriendlyContainers />}
                          />
                        }
                      />
                      <Route
                        path="/containers/:uid"
                        element={
                          <ByInterface
                            classic={<ContainerDetails />}
                            friendly={<FriendlyContainer />}
                          />
                        }
                      />
                      <Route path="/sessions" element={<Sessions />} />
                      <Route
                        path="/sessions/:uid"
                        element={<SessionDetails />}
                      />
                      <Route element={<IdentityAccessGuard />}>
                        <Route
                          path="/access-policies"
                          element={<AccessPolicies />}
                        />
                        <Route
                          path="/access-policies/new"
                          element={
                            <ByInterface
                              classic={
                                <Navigate to="/access-policies" replace />
                              }
                              friendly={<FriendlyPolicy />}
                            />
                          }
                        />
                        <Route
                          path="/access-policies/:id"
                          element={
                            <ByInterface
                              classic={
                                <Navigate to="/access-policies" replace />
                              }
                              friendly={<FriendlyPolicy />}
                            />
                          }
                        />
                      </Route>
                      <Route path="/ssh-identities" element={<SSHIdentities />}>
                        <Route
                          path="new/:code"
                          element={<SSHApproval flow="new" />}
                        />
                        <Route
                          path="confirm/:code"
                          element={<SSHApproval flow="confirm" />}
                        />
                      </Route>
                      <Route element={<LegacyAccessGuard />}>
                        <Route
                          path="/sshkeys/public-keys"
                          element={<PublicKeys />}
                        />
                        <Route path="/secure-vault" element={<SecureVault />} />
                        <Route
                          path="/firewall-rules"
                          element={
                            <FeatureGate
                              feature="Firewall Rules"
                              description="Control SSH connections to your devices with allow and deny rules evaluated by priority."
                            >
                              <FirewallRules />
                            </FeatureGate>
                          }
                        />
                      </Route>
                      {getConfig().webEndpoints && (
                        <Route
                          path="/web-endpoints"
                          element={
                            <FeatureGate
                              feature="Web Endpoints"
                              description="Tunnel HTTP traffic to services running on your devices through unique URLs."
                            >
                              <WebEndpoints />
                            </FeatureGate>
                          }
                        />
                      )}
                      <Route
                        path="/team"
                        element={
                          <ByInterface
                            classic={<Team />}
                            friendly={<FriendlyTeam />}
                          />
                        }
                      />
                      <Route
                        path="/remote-access"
                        element={
                          <ByInterface
                            classic={<Navigate to="/settings/ssh" replace />}
                            friendly={<FriendlyRemoteAccess />}
                          />
                        }
                      />
                      <Route path="/settings" element={<SettingsLayout />}>
                        <Route path="general" element={<GeneralSettings />} />
                        <Route
                          path="devices"
                          element={
                            <ByInterface
                              classic={<Navigate to="../ssh" replace />}
                              friendly={<FriendlyDeviceSettings />}
                            />
                          }
                        />
                        <Route
                          path="ssh"
                          element={
                            <ByInterface
                              classic={<SshSettings />}
                              friendly={
                                <Navigate to="/remote-access" replace />
                              }
                            />
                          }
                        />
                        {features().billing && (
                          <Route path="billing" element={<BillingSettings />} />
                        )}
                        <Route
                          path="banner"
                          element={<Navigate to="../ssh" replace />}
                        />
                      </Route>
                      <Route
                        path="/preferences"
                        element={<PreferencesLayout />}
                      >
                        <Route
                          path="appearance"
                          element={<AppearancePreferences />}
                        />
                        <Route
                          path="terminal"
                          element={<TerminalPreferences />}
                        />
                        <Route
                          path="recordings"
                          element={<RecordingsPreferences />}
                        />
                        <Route
                          path="browser-identity"
                          element={<BrowserIdentityPreferences />}
                        />
                        <Route
                          path="recent-devices"
                          element={<RecentDevicesPreferences />}
                        />
                      </Route>
                      <Route path="/account" element={<AccountLayout />}>
                        <Route path="profile" element={<AccountProfile />} />
                        <Route path="security" element={<AccountSecurity />} />
                        <Route
                          path="connected-apps"
                          element={<AccountConnectedApps />}
                        />
                        <Route
                          path="danger-zone"
                          element={<AccountDangerZone />}
                        />
                      </Route>
                      <Route
                        path="/ai"
                        element={
                          <ByInterface
                            classic={<Mcp />}
                            friendly={<FriendlyAi />}
                          />
                        }
                      />
                    </Route>
                  </Route>
                </Route>
              </Route>
            </Route>
          </Route>
        </Route>
        <Route path="*" element={<NotFound />} />
      </Routes>
      <SignOutHost />
    </Suspense>
  );
}
