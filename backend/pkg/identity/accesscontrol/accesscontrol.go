package accesscontrol

const (
	SuperAdmin = "SUPER_ADMIN"
	Member     = "MEMBER"

	ReviewMembers = "member:review"
	ManageOrders  = "order:manage"
	ManageCatalog = "catalog:manage"
	Shop          = "shop:use"
	CreateUser    = "user:create"
	AssignRole    = "role:assign"
)

func Allows(role, action string) bool {
	switch role {
	case "admin":
		return action == ReviewMembers || action == ManageOrders || action == ManageCatalog || action == CreateUser || action == AssignRole
	case "member":
		return action == Shop
	default:
		return false
	}
}

func APIRole(role string) string {
	switch role {
	case "admin":
		return SuperAdmin
	case "member":
		return Member
	default:
		return ""
	}
}

func StoredRole(role string) string {
	switch role {
	case SuperAdmin:
		return "admin"
	case Member:
		return "member"
	default:
		return ""
	}
}
