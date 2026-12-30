import type {
  AcceptDevicePairingResponse,
  AccessPolicy,
  Container,
  ContainerActivity,
  ContainerHost,
  ContainerPolicy,
  ApiKey,
  Device,
  DeviceLocation,
  FirewallRulesResponse,
  GetLicenseResponse,
  GetSshApprovalResponses,
  GetStatusDevicesResponse,
  GetTelemetryResponse,
  Info,
  ListWebSshSessionsResponse,
  MembershipInvitation,
  ProvisioningKey,
  ProvisioningKeyEvent,
  Namespace,
  PublicKeyResponse,
  Session,
  SshIdentity,
  Tag,
  UserAdminResponse,
  UserAuth,
  UserSession,
  Webendpoint,
  Customer,
  PaymentMethod,
} from "@/client";
import type { MapPalette } from "@/pages/device-map/mapModel";
import type { RecordingMeta } from "@/utils/recordings";

/**
 * Builds a user as the admin API returns it for a test: confirmed, not an admin and not awaiting
 * approval, so a case names only what it is about.
 */
export function mockAdminUser(
  overrides: Partial<UserAdminResponse> = {},
): UserAdminResponse {
  return {
    id: "user-id-1",
    name: "Alice Smith",
    email: "alice@example.com",
    username: "alice",
    status: "confirmed",
    admin: false,
    created_at: "2024-01-01T00:00:00Z",
    last_login: "2024-06-01T00:00:00Z",
    ...overrides,
  };
}

/**
 * Builds the answer to accepting a pairing code: the device's uid, the namespace it joined and
 * the member who owns it.
 */
export function mockPairingAccepted(
  overrides: Partial<AcceptDevicePairingResponse> = {},
): AcceptDevicePairingResponse {
  return {
    uid: "new-uid",
    tenant_id: "t1",
    namespace: "my-ns",
    owner_id: "user-1",
    ...overrides,
  };
}

/**
 * Builds a signed-in user for a test. Every field has a value, so a case names only what it is about
 * and the rest stays out of the way.
 */
export function mockUserAuth(overrides: Partial<UserAuth> = {}): UserAuth {
  return {
    token:
      "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJleHAiOjk5OTk5OTk5OTksInN1YiI6InRlc3QifQ.fake-sig",
    id: "user-123",
    origin: "local",
    user: "admin",
    name: "Admin User",
    email: "admin@test.com",
    recovery_email: "recovery@test.com",
    tenant: "tenant-456",
    role: "owner",
    mfa: false,
    admin: false,
    max_namespaces: -1,
    auth_methods: ["local"],
    onboarding_survey: "answered",
    impersonated: false,
    ...overrides,
  };
}

/**
 * Builds the instance info for a test: set up, with local sign-in and without SAML, so a case names
 * only what it is about.
 */
export function mockInfo(overrides: Partial<Info> = {}): Info {
  return {
    version: "0.0.0",
    endpoints: null,
    setup: true,
    authentication: { local: true, saml: false },
    ...overrides,
  };
}

/**
 * Builds a namespace for a test. Every field has a value, so a case names only what it is about
 * and the rest stays out of the way.
 */
export function mockNamespace(overrides: Partial<Namespace> = {}): Namespace {
  return {
    name: "my-namespace",
    owner: "user-123",
    tenant_id: "tenant-456",
    members: [
      {
        id: "user-123",
        added_at: "2024-01-01T00:00:00Z",
        role: "owner",
        email: "admin@test.com",
        account_status: "confirmed",
      },
    ],
    settings: {
      session_record: false,
      connection_announcement: "",
      legacy: false,
      require_verified_device_key: false,
    },
    max_devices: 3,
    created_at: "2024-01-01T00:00:00Z",
    billing: null,
    devices_pending_count: 0,
    devices_accepted_count: 0,
    devices_rejected_count: 0,
    devices_removed_count: 0,
    ...overrides,
  };
}

/**
 * Builds a tag for a test. Every field has a value, so a case names only what it is about
 * and the rest stays out of the way.
 */
export function mockTag(overrides: Partial<Tag> = {}): Tag {
  return {
    name: "tag",
    tenant_id: "tenant-456",
    created_at: "2024-01-01T00:00:00Z",
    updated_at: "2024-01-01T00:00:00Z",
    ...overrides,
  };
}

/**
 * Builds an accepted device for a test. Every field has a value, so a case names only what it is about
 * and the rest stays out of the way.
 */
export function mockDevice(overrides: Partial<Device> = {}): Device {
  return {
    uid: "device-uid-1",
    name: "my-device",
    status: "accepted",
    online: true,
    namespace: "my-namespace",
    tenant_id: "tenant-456",
    tags: [],
    last_seen: "2024-01-15T00:00:00Z",
    created_at: "2024-01-01T00:00:00Z",
    identity: { mac: "aa:bb:cc:dd:ee:ff" },
    info: {
      id: "ubuntu",
      pretty_name: "Ubuntu 22.04",
      arch: "x86_64",
      platform: "native",
      version: "0.14.0",
    },
    remote_addr: "1.2.3.4",
    ...overrides,
  };
}

/**
 * Builds a map location for a test: one online device at 0,0 unless overridden.
 */
export function mockDeviceLocation(
  overrides: Partial<DeviceLocation> = {},
): DeviceLocation {
  return { latitude: 0, longitude: 0, devices: 1, online: 1, ...overrides };
}

/**
 * Builds a closed session, with a device attached for a test. Every field has a value, so a case names only what it is about
 * and the rest stays out of the way.
 */
export function mockSession(overrides: Partial<Session> = {}): Session {
  const device = mockDevice();
  return {
    uid: "session-1",
    device_uid: device.uid,
    device,
    tenant_id: device.tenant_id,
    username: "root",
    ip_address: "192.168.0.1",
    started_at: "2024-01-01T00:00:00Z",
    last_seen: "2024-01-01T01:00:00Z",
    active: false,
    authenticated: true,
    recorded: false,
    web: false,
    intent: "",
    client_name: "",
    position: { latitude: 0, longitude: 0 },
    events: { types: ["pty-req", "shell"], seats: [0], first: "pty-req" },
    ...overrides,
  };
}

/**
 * Builds a firewall rule for a test. Every field has a value, so a case names only what it is about
 * and the rest stays out of the way.
 */
export function mockFirewallRule(
  overrides: Partial<FirewallRulesResponse> = {},
): FirewallRulesResponse {
  return {
    id: "rule-1",
    tenant_id: "tenant-456",
    priority: 1,
    action: "allow",
    active: true,
    source_ip: ".*",
    username: ".*",
    filter: { hostname: ".*", tags: [] },
    ...overrides,
  };
}

/**
 * Builds a public key for a test. Every field has a value, so a case names only what it is about
 * and the rest stays out of the way.
 */
export function mockPublicKey(
  overrides: Partial<PublicKeyResponse> = {},
): PublicKeyResponse {
  return {
    data: btoa("ssh-rsa AAAA test"),
    fingerprint: "aa:bb:cc:dd",
    created_at: "2024-01-01T00:00:00Z",
    tenant_id: "tenant-456",
    name: "my-key",
    filter: { hostname: ".*", tags: [] },
    username: ".*",
    ...overrides,
  };
}

/**
 * Builds the device status counts for a test. Every field has a value, so a case names only what it is about
 * and the rest stays out of the way.
 */
export function mockStats(
  overrides: Partial<GetStatusDevicesResponse> = {},
): GetStatusDevicesResponse {
  return {
    registered_devices: 0,
    online_devices: 0,
    pending_devices: 0,
    rejected_devices: 0,
    active_sessions: 0,
    ...overrides,
  };
}

/**
 * Builds an access policy for a test. Every field has a value, so a case names only what it is about
 * and the rest stays out of the way.
 */
export function mockAccessPolicy(
  overrides: Partial<AccessPolicy> = {},
): AccessPolicy {
  return {
    id: "policy-1",
    name: "default-policy",
    subject: { type: "all-members", value: "" },
    filter: { all: true, tags: [] },
    logins: ["root"],
    source_ip: [],
    action: "allow",
    require_reauth: false,
    subject_matches: true,
    created_at: "2024-01-01T00:00:00Z",
    updated_at: "2024-01-01T00:00:00Z",
    ...overrides,
  };
}

/** Builds a running container of the shop project for a test, one the person may enter and operate. */
export function mockContainer(overrides: Partial<Container> = {}): Container {
  return {
    id: "aa",
    name: "shop-web-1",
    image: "nginx:1.29",
    state: "running",
    project: "shop",
    service: "web",
    labels: {},
    host_hold: "",
    exit_code: 0,
    started_at: null,
    finished_at: null,
    device_uid: "d1",
    device_name: "server-1",
    device_online: true,
    operations: ["view", "exec", "operate"],
    ...overrides,
  };
}

/** Builds an online device with Docker for a test, with two of its three containers running. */
export function mockContainerHost(
  overrides: Partial<ContainerHost> = {},
): ContainerHost {
  return {
    device_uid: "d1",
    device_name: "server-1",
    online: true,
    last_seen: "2026-01-01T00:00:00Z",
    tags: [],
    can_connect: true,
    running: 2,
    total: 3,
    engine: {
      name: "Docker",
      version: "29.10.2",
      api_version: "1.57",
      os: "Debian 13",
      kernel: "7.3",
      arch: "x86_64",
      storage_driver: "overlayfs",
      cpus: 12,
      memory: 32 * 1024 ** 3,
      images: 3,
    },
    ...overrides,
  };
}

/** Builds a finished command in a container for a test, run by a user and allowed. */
export function mockContainerActivity(
  overrides: Partial<ContainerActivity> = {},
): ContainerActivity {
  return {
    id: "a1",
    started_at: "2026-12-28T10:00:00Z",
    ended_at: "2026-12-28T10:00:05Z",
    principal: { kind: "user", id: "user-123" },
    ip_address: "203.0.113.7",
    device_uid: "d1",
    device_name: "server-1",
    container_id: "4c01db0b339c55",
    container_name: "shop-web-1",
    operation: "exec",
    action: "container exec",
    target: "",
    command: "ls -l /data",
    command_cut: false,
    outcome: "allowed",
    refusal: "",
    ...overrides,
  };
}

/**
 * Builds a container policy for a test: every member may view and enter the containers of the shop
 * project.
 */
export function mockContainerPolicy(
  overrides: Partial<ContainerPolicy> = {},
): ContainerPolicy {
  return {
    id: "container-policy-1",
    name: "shop-support",
    subject: { type: "all-members", values: [] },
    filter: { all: true, tags: [] },
    source_ip: [],
    labels: { "com.docker.compose.project": "shop" },
    operations: ["exec"],
    host_access: false,
    subject_matches: true,
    created_at: "2024-01-01T00:00:00Z",
    updated_at: "2024-01-01T00:00:00Z",
    ...overrides,
  };
}

/**
 * Builds an API key for a test: an `mcp` connection named claude with the observer role that never
 * expires.
 */
export function mockApiKey(overrides: Partial<ApiKey> = {}): ApiKey {
  return {
    id: "c629572a-b643-4301-90fe-4572b00d007e",
    name: "claude",
    role: "observer",
    type: "mcp",
    tenant_id: "00000000-0000-4000-0000-000000000000",
    expires_in: 0,
    created_at: "2024-01-01T00:00:00Z",
    updated_at: "2024-01-01T00:00:00Z",
    ...overrides,
  };
}

/**
 * Builds an SSH identity for a test: a key a person enrolled by hand.
 */
export function mockSshIdentity(
  overrides: Partial<SshIdentity> = {},
): SshIdentity {
  return {
    id: "identity-1",
    principal_id: "user-1",
    principal_name: "admin",
    principal_email: "admin@example.com",
    principal_type: "user",
    fingerprint: "SHA256:abc",
    name: "laptop",
    source: "manual",
    created_at: "2024-01-01T00:00:00Z",
    ...overrides,
  };
}

/**
 * Builds a web endpoint for a test. Every field has a value, so a case names only what it is about
 * and the rest stays out of the way.
 */
export function mockWebEndpoint(
  overrides: Partial<Webendpoint> = {},
): Webendpoint {
  return {
    address: "abc123",
    full_address: "abc123.endpoints.shellhub.io",
    namespace: "tenant-456",
    device_uid: "device-uid-1",
    host: "localhost",
    port: 8080,
    ttl: 3600,
    tls: { enabled: false, verify: false, domain: "" },
    expires_in: "2025-01-01T00:00:00Z",
    created_at: "2024-01-01T00:00:00Z",
    ...overrides,
  };
}

/**
 * Builds an installed licence, unexpired for a test. Every field has a value, so a case names only what it is about
 * and the rest stays out of the way.
 */
export function mockLicense(
  overrides: Partial<GetLicenseResponse> = {},
): GetLicenseResponse {
  return {
    id: "license-1",
    expired: false,
    about_to_expire: false,
    request_host: "shellhub.example.com",
    domain_allowed: true,
    grace_period: false,
    issued_at: 1704067200,
    starts_at: 1704067200,
    expires_at: 1735689600,
    allowed_regions: [],
    customer: { id: "cus-1", name: "Test", email: "test@test.com" },
    features: {
      devices: -1,
      session_recording: true,
      firewall_rules: true,
      reports: true,
      login_link: true,
      billing: true,
    },
    ...overrides,
  };
}

/**
 * Builds the admin telemetry status for a test: on, not forced off, and a preview of one instance
 * heartbeat as the collector receives it, so a case names only what it is about.
 */
export function mockTelemetryStatus(
  overrides: Partial<GetTelemetryResponse> = {},
): GetTelemetryResponse {
  return {
    enabled: true,
    disabled_by_environment: false,
    preview: [
      {
        event: "instance heartbeat",
        distinct_id: "55555555-5555-4555-8555-555555555555",
        options: { process_person_profile: false },
        properties: { edition: "enterprise", devices_accepted: 10 },
      },
    ],
    ...overrides,
  };
}

/**
 * Builds a provisioning key with an allowance left for a test. Every field has a value, so a case names only what it is about
 * and the rest stays out of the way.
 */
export function mockProvisioningKey(
  overrides: Partial<ProvisioningKey> = {},
): ProvisioningKey {
  return {
    id: "key-digest-1",
    tenant_id: "tenant-456",
    name: "default-key",
    mode: "manual",
    reusable: true,
    usage_limit: 0,
    used_times: 0,
    ephemeral: false,
    replace_offline_devices: true,
    tags: [],
    revoked: false,
    disabled: false,
    created_at: "2024-01-01T00:00:00Z",
    updated_at: "2024-01-01T00:00:00Z",
    ...overrides,
  };
}

/**
 * Builds one registration in a provisioning key's history for a test: a device's first, current
 * registration on a fixed day in the past, so a case names only what it is about.
 */
export function mockProvisioningKeyEvent(
  overrides: Partial<ProvisioningKeyEvent> = {},
): ProvisioningKeyEvent {
  return {
    id: "event-1",
    provisioning_key_id: "key-digest-1",
    tenant_id: "tenant-456",
    device_uid: "device-1",
    hostname: "edge-01",
    ephemeral: false,
    re_registration: false,
    timestamp: "2024-03-05T10:00:00Z",
    is_current: true,
    attempts: 1,
    ...overrides,
  };
}

/**
 * Builds the sidecar of a recording the browser holds for a test. Every field has a value, so a case
 * names only what it is about and the rest stays out of the way.
 */
export function mockRecordingMeta(
  overrides: Partial<RecordingMeta> = {},
): RecordingMeta {
  return {
    id: "local-1",
    deviceName: "web-01",
    deviceUid: "dev-1",
    username: "root",
    sessionUid: "session-1",
    width: 80,
    height: 24,
    durationSec: 10,
    createdAt: 0,
    size: 0,
    ...overrides,
  };
}

/**
 * Builds an SSH login approval that is pending and asks to add a new key (`kind: "identity"`), with
 * its 90 seconds still to run. A re-authentication or a decided approval has to override `kind` or
 * `state`.
 */
export function mockSshApproval(
  overrides: Partial<GetSshApprovalResponses[200]> = {},
): GetSshApprovalResponses[200] {
  return {
    code: "WXYZ2K7Q",
    kind: "identity",
    fingerprint: "SHA256:abc",
    sshid: "root@my-namespace.device",
    device_name: "device",
    username: "root",
    ip_address: "10.0.0.1",
    requested_at: "2026-07-27T12:00:00Z",
    expires_in_seconds: 90,
    namespace: "my-namespace",
    state: "pending",
    ...overrides,
  };
}

/**
 * A pending observer invitation to my-namespace that expires in a week. An expired one has to
 * override `expires_at`.
 */
export function mockMembershipInvitation(
  overrides: Partial<MembershipInvitation> = {},
): MembershipInvitation {
  const user = overrides.user ?? {
    id: "invitee-id",
    email: "invitee@example.com",
  };
  return {
    namespace: { tenant_id: "tenant-1", name: "my-namespace" },
    user,
    invited_by: "owner-id",
    created_at: "2024-01-01T00:00:00Z",
    updated_at: "2024-01-01T00:00:00Z",
    expires_at: new Date(Date.now() + 7 * 24 * 60 * 60 * 1000).toISOString(),
    status: "pending",
    status_updated_at: "2024-01-01T00:00:00Z",
    role: "observer",
    invite_url: `https://shellhub.test/accept-invite?invite=${user.id}`,
    ...overrides,
  };
}

/**
 * A legacy namespace: public keys, firewall and password for SSH, a
 * tenant alone to enroll a device. Everything else is mockNamespace's.
 */
export function mockLegacyNamespace(
  overrides: Partial<Namespace> = {},
): Namespace {
  const base = mockNamespace(overrides);
  return {
    ...base,
    settings: {
      session_record: false,
      connection_announcement: "",
      require_verified_device_key: false,
      ...base.settings,
      legacy: true,
    },
  };
}

/**
 * Builds a device map palette for a test, each colour a distinct rgb() so an assertion can tell
 * which one a layer drew.
 */
export function mockMapPalette(
  overrides: Partial<MapPalette> = {},
): MapPalette {
  return {
    online: "rgb(0, 200, 0)",
    partial: "rgb(200, 200, 0)",
    offline: "rgb(200, 0, 0)",
    muted: "rgb(100, 100, 100)",
    halo: "rgb(0, 0, 0)",
    text: "rgb(255, 255, 255)",
    selection: "rgb(0, 0, 255)",
    background: "rgb(20, 20, 20)",
    land: "rgb(30, 30, 30)",
    border: "rgb(60, 60, 60)",
    label: "rgb(150, 150, 150)",
    ...overrides,
  };
}

/**
 * Builds a web terminal the server keeps for a test: detached, in the seeded namespace, opened an
 * hour before it detached, so a case names only what it is about.
 */
export function mockKeptTerminal(
  overrides: Partial<ListWebSshSessionsResponse[number]> = {},
): ListWebSshSessionsResponse[number] {
  return {
    session: "uid-1",
    tenant_id: "tenant-456",
    device: "device-1",
    device_name: "web-01",
    username: "root",
    container: null,
    opened_at: "2026-12-04T08:00:00Z",
    detached_at: "2026-12-04T09:00:00Z",
    attached: false,
    ...overrides,
  };
}

/**
 * Builds a browser signed in to the account, not the current one and not a support session,
 * signed in and last seen on fixed dates. Every field has a value, so a case names only what it
 * is about.
 */
export function mockUserSession(
  overrides: Partial<UserSession> = {},
): UserSession {
  return {
    id: "session-1",
    browser: "Firefox",
    os: "Linux",
    remote_ip: "203.0.113.7",
    impersonated: false,
    current: false,
    created_at: "2026-12-15T10:00:00Z",
    last_seen_at: "2026-12-15T11:00:00Z",
    ...overrides,
  };
}

/**
 * Builds a saved card for a test: a Visa that is not the default.
 */
export function mockPaymentMethod(
  overrides: Partial<PaymentMethod> = {},
): PaymentMethod {
  return {
    id: "pm_123",
    number: "xxxxxxxxxxxx4242",
    brand: "visa",
    exp_month: 12,
    exp_year: 2030,
    cvc: "***",
    default: false,
    ...overrides,
  };
}

/**
 * Builds a billing customer for a test, with one saved card that is not the default.
 */
export function mockCustomer(overrides: Partial<Customer> = {}): Customer {
  return {
    id: "cus_123",
    name: "Alice",
    email: "alice@example.com",
    payment_methods: [mockPaymentMethod()],
    ...overrides,
  };
}
