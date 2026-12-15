package domain

import "time"

type Meta struct {
	ID        int64     `json:"id" db:"id"`
	Version   int64     `json:"version" db:"version"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
	UpdatedAt time.Time `json:"updated_at" db:"updated_at"`
}

type ProjectInput struct {
	Code      string `json:"kode" db:"code"`
	Name      string `json:"nama" db:"name"`
	Client    string `json:"klien" db:"client"`
	StartDate string `json:"mulai" db:"start_date"`
	EndDate   string `json:"selesai" db:"end_date"`
	Status    string `json:"status" db:"status"`
	Notes     string `json:"catatan" db:"notes"`
}

type Project struct {
	Meta
	ProjectInput
	Progress        int `json:"progress" db:"progress"`
	TotalStages     int `json:"total_stages" db:"total_stages"`
	CompletedStages int `json:"completed_stages" db:"completed_stages"`
}

type PersonInput struct {
	Name     string `json:"nama" db:"name"`
	JobTitle string `json:"jabatan" db:"job_title"`
	Division string `json:"divisi" db:"division"`
	Skills   string `json:"skill" db:"skills"`
	Notes    string `json:"catatan" db:"notes"`
}
type Person struct {
	Meta
	PersonInput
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
	Name        string  `json:"nama" db:"name"`
	Division    string  `json:"divisi" db:"division"`
	Target      string  `json:"target" db:"target_date"`
	Weight      int     `json:"bobot" db:"weight"`
	Done        bool    `json:"done" db:"done"`
	DoneAt      string  `json:"doneAt" db:"completed_on"`
	Notes       string  `json:"catatan" db:"notes"`
	Source      string  `json:"src" db:"source"`
	AssigneeIDs []int64 `json:"assignee_ids" db:"assignee_ids"`
}
type Stage struct {
	ID        int64 `json:"id" db:"id"`
	ProjectID int64 `json:"project_id" db:"project_id"`
	Position  int   `json:"position" db:"position"`
	StageInput
}

type Member struct {
	PersonID int64  `json:"person_id" db:"person_id"`
	Role     string `json:"role" db:"role"`
	Label    string `json:"label" db:"label"`
}
type RACIAssignment struct {
	Activity      string `json:"activity" db:"activity_key"`
	Subject       string `json:"subject" db:"subject"`
	StakeholderID *int64 `json:"stakeholder_id,omitempty" db:"stakeholder_id"`
	Value         string `json:"value" db:"value"`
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
	PICID  int64
	Limit  int
	Offset int
}
