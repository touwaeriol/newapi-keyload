// Package dto holds request/response structs shared by controllers and services.
package dto

// LoginRequest is the body of POST /api/user/login.
type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// UpdateSelfRequest is the body of PUT /api/user/self: basic info and/or password change.
// Other fields the frontend may send (e.g. language) are accepted and ignored.
type UpdateSelfRequest struct {
	DisplayName      *string `json:"display_name"`
	Password         string  `json:"password"`
	OriginalPassword string  `json:"original_password"`
}

// UserRequest is the body of POST /api/user/ (create) and PUT /api/user/ (update, with id).
// Pointer fields left out of an update keep their current value; an empty password keeps the
// current password.
type UserRequest struct {
	Id          int     `json:"id"`
	Username    string  `json:"username"`
	DisplayName *string `json:"display_name"`
	Password    string  `json:"password"`
	Role        *int    `json:"role"`
	Remark      *string `json:"remark"`
	Email       *string `json:"email"`
}

// ManageUserRequest is the body of POST /api/user/manage.
type ManageUserRequest struct {
	Id     int    `json:"id"`
	Action string `json:"action"` // enable | disable | promote | demote | delete
}

// UserView is a user as shown in the user management page. Quota fields are always 0: new-api's
// frontend expects them, the platform has no wallet.
type UserView struct {
	Id           int    `json:"id"`
	Username     string `json:"username"`
	DisplayName  string `json:"display_name"`
	Email        string `json:"email"`
	Role         int    `json:"role"`
	Status       int    `json:"status"`
	Remark       string `json:"remark"`
	Group        string `json:"group"`
	Quota        int    `json:"quota"`
	UsedQuota    int    `json:"used_quota"`
	RequestCount int    `json:"request_count"`
	CreatedAt    int64  `json:"created_at"`
	UpdatedAt    int64  `json:"updated_at"`
	LastLoginAt  int64  `json:"last_login_at"`
}

// SelfView is the logged-in user (GET /api/user/self and the auth bundle's user).
type SelfView struct {
	UserView
	Setting     string         `json:"setting"`
	Permissions map[string]any `json:"permissions"`
}

// PageData is the paginated list shape used by new-api's tables.
type PageData[T any] struct {
	Items    []T   `json:"items"`
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
}

// OptionView is one system setting in GET /api/option/.
type OptionView struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// OptionUpdateRequest is the body of PUT /api/option/; value may be a string, number or bool.
type OptionUpdateRequest struct {
	Key   string `json:"key"`
	Value any    `json:"value"`
}
