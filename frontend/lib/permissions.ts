import type {OrganizationPermissionsModel} from "@/contracts/core/v1/schema";

// Maintainers manage invitations; member management needs an administrator.
export const canOpenOrgMembers = (p: OrganizationPermissionsModel | null): boolean =>
  !!p && (p.invite || p.manage_members);
