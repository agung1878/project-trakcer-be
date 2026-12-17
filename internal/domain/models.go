package domain

import "time"

type Meta struct {
	ID        string    `json:"id" db:"id"`
	Version   int64     `json:"version" db:"version"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
	UpdatedAt time.Time `json:"updated_at" db:"updated_at"`
}

type ProjectInput struct {
	ParentProjectID *string `json:"parent_project_id" db:"parent_project_id"`
	Name            string  `json:"nama" db:"name"`
	Client          string  `json:"klien" db:"client"`
	StartDate       string  `json:"mulai" db:"start_date"`
	EndDate         string  `json:"selesai" db:"end_date"`
	Status          string  `json:"status" db:"status"`
	Notes           string  `json:"catatan" db:"notes"`
}

type Project struct {
	Meta
	ProjectInput
	Progress        int `json:"progress" db:"progress"`
	TotalStages     int `json:"total_stages" db:"total_stages"`
	CompletedStages int `json:"completed_stages" db:"completed_stages"`
}

type PersonInput struct {
	Name      string  `json:"nama" db:"name"`
	JabatanID *string `json:"jabatan_id" db:"jabatan_id"`
	Division  string  `json:"divisi" db:"division"`
	Skills    string  `json:"skill" db:"skills"`
	Notes     string  `json:"catatan" db:"notes"`
}
type Person struct {
	Meta
	PersonInput
	JobTitle    string `json:"jabatan" db:"job_title"`
	Username    string `json:"username" db:"username"`
	Email       string `json:"email" db:"email"`
	Active      bool   `json:"is_active" db:"is_active"`
	MustChange  bool   `json:"must_change_password" db:"must_change_password"`
	HasPassword bool   `json:"has_password" db:"has_password"`
}

type StakeholderInput struct {
	Name      string `json:"nama" db:"name"`
	Role      string `json:"peran" db:"role"`
	Focus     string `json:"fokus" db:"focus"`
	Style     string `json:"gaya" db:"communication_style"`
	Channel   string `json:"kanal" db:"channel"`
	Frequency string `json:"frekuensi" db:"frequency"`
	Format    string `json:"format" db:"report_format"`
}
type Stakeholder struct {
	Meta
	StakeholderInput
}

type StageInput struct {
	Name        string   `json:"nama" db:"name"`
	Division    string   `json:"divisi" db:"division"`
	Target      string   `json:"target" db:"target_date"`
	Weight      int      `json:"bobot" db:"weight"`
	Done        bool     `json:"done" db:"done"`
	DoneAt      string   `json:"doneAt" db:"completed_on"`
	Notes       string   `json:"catatan" db:"notes"`
	Source      string   `json:"src" db:"source"`
	AssigneeIDs []string `json:"assignee_ids" db:"assignee_ids"`
}
type Stage struct {
	ID        string `json:"id" db:"id"`
	ProjectID string `json:"project_id" db:"project_id"`
	Position  int    `json:"position" db:"position"`
	StageInput
}

type Member struct {
	PersonID string `json:"person_id" db:"person_id"`
	Role     string `json:"role" db:"role"`
	Label    string `json:"label" db:"label"`
}
type RACIAssignment struct {
	Activity      string  `json:"activity" db:"activity_key"`
	Subject       string  `json:"subject" db:"subject"`
	StakeholderID *string `json:"stakeholder_id,omitempty" db:"stakeholder_id"`
	Value         string  `json:"value" db:"value"`
}
type Activity struct {
	Key   string `json:"key" db:"key"`
	Label string `json:"label" db:"label"`
}
type Page[T any] struct {
	Data    []T  `json:"data"`
	Limit   int  `json:"limit"`
	Offset  int  `json:"offset"`
	HasMore bool `json:"has_more"`
}
type ProjectFilter struct {
	Query  string
	Status string
	PICID  string
	Limit  int
	Offset int
}
