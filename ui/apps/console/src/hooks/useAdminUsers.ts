import { useQuery } from "@tanstack/react-query";
import {
  getUsers as getUsersSdk,
  getUsersQueryKey,
  getUserOptions,
  type GetUsersData,
  type UserAdminResponse,
} from "../client";
import { paginatedQueryFn, type PaginatedResult } from "../api/pagination";
import { PER_PAGE } from "@/utils/pagination";
import { useAuthStore } from "../stores/authStore";
import { adminQueryDefaults } from "@/hooks/adminQueryDefaults";
import {
  groupFilter,
  operatorFilter,
  orJoined,
  propertyFilter,
  toBase64Json,
} from "@/utils/encoding";

/**
 * A subset of the user list the admin can narrow to: accounts waiting for an admin's approval, the
 * instance admins themselves, or sign-ups that never confirmed their email. The empty string is
 * every user.
 */
export type AdminUserSubset =
  | ""
  | "awaiting_approval"
  | "admin"
  | "not_confirmed";

const SUBSET_FILTERS = {
  awaiting_approval: propertyFilter("awaiting_approval", "bool", true),
  admin: propertyFilter("admin", "bool", true),
  not_confirmed: propertyFilter("status", "eq", "not-confirmed"),
} satisfies Record<Exclude<AdminUserSubset, "">, unknown>;

const USERS_SEARCH_FIELDS = ["name", "username", "email"] as const;

/**
 * The fields a user search matches, as a phrase for the search box. The phrase and the filter come
 * from the same list, so they cannot disagree.
 */
export const USERS_SEARCH_SCOPE = `${USERS_SEARCH_FIELDS.slice(0, -1).join(", ")} or ${USERS_SEARCH_FIELDS.at(-1)}`;

function buildUsersFilter(
  search: string,
  subset: AdminUserSubset,
): string | undefined {
  if (!search)
    return subset ? toBase64Json([SUBSET_FILTERS[subset]]) : undefined;

  const matches = USERS_SEARCH_FIELDS.map((field) =>
    propertyFilter(field, "contains", search),
  );
  if (!subset) return toBase64Json(matches);

  return toBase64Json([
    groupFilter(...orJoined(matches)),
    operatorFilter("and"),
    SUBSET_FILTERS[subset],
  ]);
}

interface AdminUsersQueryParams {
  page?: number;
  perPage?: number;
  search?: string;
  subset?: AdminUserSubset;
}

/**
 * Query options for a page of users for the admin list. Nothing is requested unless isAdmin, and a
 * 401 is never retried.
 */
export function adminUsersQueryOptions(
  {
    page = 1,
    perPage = PER_PAGE,
    search = "",
    subset = "",
  }: AdminUsersQueryParams,
  isAdmin: boolean,
) {
  const query: GetUsersData["query"] = { page, per_page: perPage };
  const filter = buildUsersFilter(search, subset);
  if (filter) query.filter = filter;
  const options = { query };

  return {
    queryKey: getUsersQueryKey(options),
    queryFn: paginatedQueryFn(getUsersSdk, options),
    enabled: isAdmin,
    ...adminQueryDefaults,
  };
}

/**
 * A page of users for the admin list. Admin-only, so it does not run for anyone else.
 */
export function useAdminUsers(params: AdminUsersQueryParams = {}) {
  const isAdmin = useAuthStore((s) => s.isAdmin);
  const result = useQuery<PaginatedResult<UserAdminResponse>>(
    adminUsersQueryOptions(params, isAdmin),
  );

  return {
    users: result.data?.data ?? [],
    totalCount: result.data?.totalCount ?? 0,
    isLoading: result.isLoading,
    error: result.error,
    isError: result.isError,
  };
}

/**
 * One user by id. An empty id issues no request, which is how a caller skips the lookup.
 */
export function useAdminUser(id: string) {
  const isAdmin = useAuthStore((s) => s.isAdmin);

  return useQuery({
    ...getUserOptions({ path: { id } }),
    enabled: isAdmin && !!id,
    ...adminQueryDefaults,
  });
}
