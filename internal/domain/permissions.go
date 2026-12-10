package domain

// Permission bitmasks aligned with Xamt.Servers.Permissions.
const (
	PermViewChannel    int32 = 1 << 0
	PermSendMessages   int32 = 1 << 1
	PermManageMessages int32 = 1 << 2
	PermKickMembers    int32 = 1 << 3
	PermBanMembers     int32 = 1 << 4 // Elixir :ban_members (not manage_invites)
	PermManageChannels int32 = 1 << 5
	PermManageServer   int32 = 1 << 6

	DefaultMemberPermissions int32 = PermViewChannel | PermSendMessages
	DefaultAdminPermissions  int32 = PermViewChannel | PermSendMessages | PermManageMessages |
		PermKickMembers | PermBanMembers | PermManageChannels | PermManageServer
	OwnerPermissions int32 = DefaultAdminPermissions
)

func HasPermission(mask, perm int32) bool {
	return (mask & perm) == perm
}
