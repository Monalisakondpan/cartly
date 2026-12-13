import { ADMIN_SESSION, CUSTOMER_SESSION, OWNER_SESSION, type TokenSet } from './session'

export type AccountTarget = { set: TokenSet; loginPath: string; homePath: string; homeLabel: string }

const TARGETS: Record<string, AccountTarget> = {
  seller: { set: OWNER_SESSION, loginPath: '/login', homePath: '/dashboard', homeLabel: 'Back to Dashboard' },
  customer: { set: CUSTOMER_SESSION, loginPath: '/login', homePath: '/my-orders', homeLabel: 'Back to My Orders' },
  admin: { set: ADMIN_SESSION, loginPath: '/admin/login', homePath: '/admin', homeLabel: 'Back to Admin' },
}

/** Which session an /account/:role page manages, or null for an unknown role. */
export function accountSession(role: string | undefined): AccountTarget | null {
  return (role && TARGETS[role]) || null
}

/** The account page path for a server role (owner, customer, admin). */
export function accountPath(serverRole: string): string {
  return serverRole === 'owner' ? '/account/seller' : `/account/${serverRole}`
}
