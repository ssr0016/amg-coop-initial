package user

type User struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	Email             string `json:"email"`
	MemberID          string `json:"memberId"`
	Contact           string `json:"contact"`
	Role              string `json:"role"`
	Status            string `json:"status"`
	CredentialVersion int64  `json:"-"`
}

const (
	Pending  = "pending"
	Approved = "approved"
	Rejected = "rejected"
)
