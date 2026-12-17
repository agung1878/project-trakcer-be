-- Keep legacy code values in storage; project codes are no longer part of the API.
-- Existing projects become top-level projects without rewriting their records.
ALTER TABLE projects ADD COLUMN parent_project_id bigint;
ALTER TABLE projects ADD CONSTRAINT projects_parent_fk
    FOREIGN KEY (parent_project_id) REFERENCES projects(id) ON DELETE RESTRICT;
ALTER TABLE projects ADD CONSTRAINT projects_parent_not_self
    CHECK (parent_project_id IS NULL OR parent_project_id <> id);
CREATE INDEX projects_parent_idx ON projects (parent_project_id);
