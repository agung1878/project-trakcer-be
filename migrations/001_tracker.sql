CREATE TABLE projects (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code text NOT NULL DEFAULT '',
    name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 200),
    client text NOT NULL DEFAULT '',
    start_date date NOT NULL,
    end_date date NOT NULL CHECK (end_date >= start_date),
    status text NOT NULL CHECK (status IN ('Belum mulai','Berjalan','Berisiko','Terlambat','Selesai','Ditunda')),
    notes text NOT NULL DEFAULT '',
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX projects_status_dates_idx ON projects (status, start_date, id);

CREATE TABLE people (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 200),
    job_title text NOT NULL DEFAULT '',
    division text NOT NULL DEFAULT '',
    skills text NOT NULL DEFAULT '',
    notes text NOT NULL DEFAULT '',
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE stakeholders (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 200),
    role text NOT NULL CHECK (role IN ('BOD','Klien','Internal','Lainnya')),
    focus text NOT NULL DEFAULT '',
    communication_style text NOT NULL DEFAULT '',
    channel text NOT NULL DEFAULT '',
    frequency text NOT NULL DEFAULT '',
    report_format text NOT NULL DEFAULT '',
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE project_members (
    project_id bigint NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    person_id bigint NOT NULL REFERENCES people(id),
    role text NOT NULL CHECK (role IN ('pic','apic','prog','uiux','qa','lain')),
    label text NOT NULL DEFAULT '',
    position integer NOT NULL CHECK (position >= 0),
    PRIMARY KEY (project_id, person_id, role),
    UNIQUE (project_id, position)
);
CREATE UNIQUE INDEX project_single_pic_idx ON project_members (project_id, role) WHERE role IN ('pic','apic');
CREATE INDEX project_members_person_idx ON project_members (person_id);

CREATE TABLE stages (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id bigint NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 200),
    division text NOT NULL CHECK (division IN ('Product','UI/UX','Programmer','QA','Lainnya')),
    target_date date,
    weight integer NOT NULL CHECK (weight BETWEEN 1 AND 10),
    done boolean NOT NULL DEFAULT false,
    completed_on date,
    notes text NOT NULL DEFAULT '',
    source text NOT NULL DEFAULT '' CHECK (source IN ('','plane')),
    position integer NOT NULL CHECK (position >= 0),
    CHECK (done OR completed_on IS NULL),
    CONSTRAINT stages_position_unique UNIQUE (project_id, position) DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX stages_target_idx ON stages (target_date) WHERE NOT done;
CREATE INDEX stages_completed_idx ON stages (completed_on) WHERE done;
CREATE TABLE stage_assignees (
    stage_id bigint NOT NULL REFERENCES stages(id) ON DELETE CASCADE,
    person_id bigint NOT NULL REFERENCES people(id),
    position integer NOT NULL CHECK (position >= 0),
    PRIMARY KEY (stage_id, person_id),
    UNIQUE (stage_id, position)
);
CREATE INDEX stage_assignees_person_idx ON stage_assignees (person_id);

CREATE TABLE project_stakeholders (
    project_id bigint NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    stakeholder_id bigint NOT NULL REFERENCES stakeholders(id),
    position integer NOT NULL CHECK (position >= 0),
    PRIMARY KEY (project_id, stakeholder_id),
    UNIQUE (project_id, position)
);
CREATE INDEX project_stakeholders_stakeholder_idx ON project_stakeholders (stakeholder_id);

CREATE TABLE raci_activities (
    key text PRIMARY KEY,
    label text NOT NULL,
    position integer NOT NULL UNIQUE
);
INSERT INTO raci_activities (key,label,position) VALUES
('scope','Persetujuan scope dan anggaran',0),('chg','Perubahan scope',1),
('dsg','Persetujuan desain',2),('rpt','Laporan progres rutin',3),
('esk','Eskalasi risiko atau keterlambatan',4),('uat','Uji terima (UAT)',5),
('bast','Serah terima (BAST)',6),('kom','Keputusan komersial',7);

CREATE TABLE raci_assignments (
    project_id bigint NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    activity_key text NOT NULL REFERENCES raci_activities(key),
    subject_key text NOT NULL,
    stakeholder_id bigint,
    value text NOT NULL CHECK (value IN ('R','A','C','I')),
    PRIMARY KEY (project_id, activity_key, subject_key),
    FOREIGN KEY (project_id, stakeholder_id) REFERENCES project_stakeholders(project_id, stakeholder_id) ON DELETE CASCADE,
    CHECK ((subject_key = 'pic' AND stakeholder_id IS NULL) OR
           (stakeholder_id IS NOT NULL AND subject_key = 'stakeholder:' || stakeholder_id::text))
);
