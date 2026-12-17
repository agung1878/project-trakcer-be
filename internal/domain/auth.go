package domain

type JabatanInput struct {
	Name          string   `json:"nama"`
	Notes         string   `json:"catatan"`
	Active        bool     `json:"is_active"`
	PermissionIDs []string `json:"permission_ids"`
}
type Jabatan struct {
	Meta
	JabatanInput
	Superadmin bool `json:"is_superadmin"`
}
type PermissionInput struct {
	Code string `json:"code"`
	Name string `json:"nama"`
}
type Permission struct {
	Meta
	PermissionInput
	System bool `json:"is_system"`
}
type AccountInput struct {
	Username   string  `json:"username"`
	Email      string  `json:"email"`
	JabatanID  *string `json:"jabatan_id"`
	Active     bool    `json:"is_active"`
	Password   string  `json:"password"`
	MustChange bool    `json:"must_change_password"`
}
type Session struct {
	Person      Person   `json:"person"`
	Permissions []string `json:"permissions"`
	Superadmin  bool     `json:"is_superadmin"`
	CSRF        string   `json:"csrf_token"`
}
