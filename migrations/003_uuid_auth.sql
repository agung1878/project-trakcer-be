CREATE TEMP TABLE uuid_map(entity text, old_id bigint, new_id uuid, PRIMARY KEY(entity,old_id));
CREATE TABLE legacy_id_map(entity text NOT NULL, old_id bigint NOT NULL, new_id uuid NOT NULL, PRIMARY KEY(entity,old_id));
CREATE TEMP TABLE saved_constraints(tbl text, name text, definition text);
INSERT INTO saved_constraints SELECT c.conrelid::regclass::text,c.conname,pg_get_constraintdef(c.oid) FROM pg_constraint c
WHERE c.connamespace=current_schema()::regnamespace AND (c.contype='f' OR (c.conrelid IN ('raci_assignments'::regclass,'projects'::regclass) AND c.contype='c'));
DO $$ DECLARE r record; BEGIN FOR r IN SELECT * FROM saved_constraints LOOP EXECUTE format('ALTER TABLE %s DROP CONSTRAINT %I',r.tbl,r.name); END LOOP; END $$;
CREATE FUNCTION pg_temp.uuid_for(entity text, old_id bigint) RETURNS uuid LANGUAGE sql STABLE AS 'SELECT new_id FROM uuid_map WHERE uuid_map.entity=$1 AND uuid_map.old_id=$2';
INSERT INTO uuid_map SELECT 'projects',id,gen_random_uuid() FROM projects;
ALTER TABLE projects ALTER COLUMN id DROP IDENTITY;
INSERT INTO uuid_map SELECT 'people',id,gen_random_uuid() FROM people;
ALTER TABLE people ALTER COLUMN id DROP IDENTITY;
INSERT INTO uuid_map SELECT 'stakeholders',id,gen_random_uuid() FROM stakeholders;
ALTER TABLE stakeholders ALTER COLUMN id DROP IDENTITY;
INSERT INTO uuid_map SELECT 'stages',id,gen_random_uuid() FROM stages;
ALTER TABLE stages ALTER COLUMN id DROP IDENTITY;
ALTER TABLE projects ALTER COLUMN id TYPE uuid USING pg_temp.uuid_for('projects',id);
ALTER TABLE projects ALTER COLUMN parent_project_id TYPE uuid USING pg_temp.uuid_for('projects',parent_project_id);
ALTER TABLE people ALTER COLUMN id TYPE uuid USING pg_temp.uuid_for('people',id);
ALTER TABLE stakeholders ALTER COLUMN id TYPE uuid USING pg_temp.uuid_for('stakeholders',id);
ALTER TABLE stages ALTER COLUMN id TYPE uuid USING pg_temp.uuid_for('stages',id);
ALTER TABLE stages ALTER COLUMN project_id TYPE uuid USING pg_temp.uuid_for('projects',project_id);
ALTER TABLE project_members ALTER COLUMN project_id TYPE uuid USING pg_temp.uuid_for('projects',project_id);
ALTER TABLE project_members ALTER COLUMN person_id TYPE uuid USING pg_temp.uuid_for('people',person_id);
ALTER TABLE stage_assignees ALTER COLUMN stage_id TYPE uuid USING pg_temp.uuid_for('stages',stage_id);
ALTER TABLE stage_assignees ALTER COLUMN person_id TYPE uuid USING pg_temp.uuid_for('people',person_id);
ALTER TABLE project_stakeholders ALTER COLUMN project_id TYPE uuid USING pg_temp.uuid_for('projects',project_id);
ALTER TABLE project_stakeholders ALTER COLUMN stakeholder_id TYPE uuid USING pg_temp.uuid_for('stakeholders',stakeholder_id);
ALTER TABLE raci_assignments ALTER COLUMN project_id TYPE uuid USING pg_temp.uuid_for('projects',project_id);
ALTER TABLE raci_assignments ALTER COLUMN stakeholder_id TYPE uuid USING pg_temp.uuid_for('stakeholders',stakeholder_id);
ALTER TABLE projects ALTER COLUMN id SET DEFAULT gen_random_uuid();
ALTER TABLE people ALTER COLUMN id SET DEFAULT gen_random_uuid();
ALTER TABLE stakeholders ALTER COLUMN id SET DEFAULT gen_random_uuid();
ALTER TABLE stages ALTER COLUMN id SET DEFAULT gen_random_uuid();
UPDATE raci_assignments SET subject_key='stakeholder:'||stakeholder_id::text WHERE stakeholder_id IS NOT NULL;
INSERT INTO legacy_id_map SELECT * FROM uuid_map;
DO $$ DECLARE r record; BEGIN FOR r IN SELECT * FROM saved_constraints LOOP EXECUTE format('ALTER TABLE %s ADD CONSTRAINT %I %s',r.tbl,r.name,r.definition); END LOOP; END $$;
CREATE TABLE jabatan (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),nama text NOT NULL CHECK(length(btrim(nama)) BETWEEN 1 AND 200),
 catatan text NOT NULL DEFAULT '',is_active boolean NOT NULL DEFAULT true,is_superadmin boolean NOT NULL DEFAULT false,
 version bigint NOT NULL DEFAULT 1,created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now());
CREATE UNIQUE INDEX jabatan_name_unique ON jabatan(lower(nama));
CREATE UNIQUE INDEX jabatan_single_superadmin ON jabatan(is_superadmin) WHERE is_superadmin;
INSERT INTO jabatan(nama) SELECT min(btrim(job_title)) FROM people WHERE btrim(job_title)<>'' GROUP BY lower(btrim(job_title));
INSERT INTO jabatan(nama,is_superadmin) VALUES('Superadmin',true) ON CONFLICT (lower(nama)) DO UPDATE SET is_superadmin=true;
ALTER TABLE people ADD COLUMN jabatan_id uuid REFERENCES jabatan(id),
 ADD COLUMN username text,ADD COLUMN email text,ADD COLUMN password_hash text,
 ADD COLUMN is_active boolean NOT NULL DEFAULT true, ADD COLUMN must_change_password boolean NOT NULL DEFAULT false;
UPDATE people SET jabatan_id=j.id FROM jabatan j WHERE lower(btrim(people.job_title))=lower(j.nama);
CREATE UNIQUE INDEX people_username_unique ON people(lower(username)) WHERE username IS NOT NULL;
CREATE UNIQUE INDEX people_email_unique ON people(lower(email)) WHERE email IS NOT NULL;
CREATE TABLE permissions (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),code text NOT NULL UNIQUE,nama text NOT NULL,
 is_system boolean NOT NULL DEFAULT false,version bigint NOT NULL DEFAULT 1,
 created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE jabatan_permissions(jabatan_id uuid REFERENCES jabatan(id) ON DELETE CASCADE,permission_id uuid REFERENCES permissions(id) ON DELETE CASCADE,PRIMARY KEY(jabatan_id,permission_id));
CREATE TABLE sessions(id uuid PRIMARY KEY DEFAULT gen_random_uuid(),token_hash text UNIQUE NOT NULL,csrf text NOT NULL,
 person_id uuid NOT NULL REFERENCES people(id) ON DELETE CASCADE,expires_at timestamptz NOT NULL,created_at timestamptz NOT NULL DEFAULT now());
CREATE INDEX sessions_person_idx ON sessions(person_id);
CREATE TABLE login_attempts(key text PRIMARY KEY,attempts integer NOT NULL DEFAULT 0,window_start timestamptz NOT NULL DEFAULT now());
INSERT INTO permissions(code,nama,is_system) VALUES('projects.view','projects · view',true);
INSERT INTO permissions(code,nama,is_system) VALUES('projects.create','projects · create',true);
INSERT INTO permissions(code,nama,is_system) VALUES('projects.edit','projects · edit',true);
INSERT INTO permissions(code,nama,is_system) VALUES('projects.delete','projects · delete',true);
INSERT INTO permissions(code,nama,is_system) VALUES('people.view','people · view',true);
INSERT INTO permissions(code,nama,is_system) VALUES('people.create','people · create',true);
INSERT INTO permissions(code,nama,is_system) VALUES('people.edit','people · edit',true);
INSERT INTO permissions(code,nama,is_system) VALUES('people.delete','people · delete',true);
INSERT INTO permissions(code,nama,is_system) VALUES('stakeholders.view','stakeholders · view',true);
INSERT INTO permissions(code,nama,is_system) VALUES('stakeholders.create','stakeholders · create',true);
INSERT INTO permissions(code,nama,is_system) VALUES('stakeholders.edit','stakeholders · edit',true);
INSERT INTO permissions(code,nama,is_system) VALUES('stakeholders.delete','stakeholders · delete',true);
INSERT INTO permissions(code,nama,is_system) VALUES('reports.view','Laporan mingguan',true);
INSERT INTO permissions(code,nama,is_system) VALUES('imports.manage','Impor Plane',true);
INSERT INTO permissions(code,nama,is_system) VALUES('exports.view','Ekspor JSON',true);
INSERT INTO permissions(code,nama,is_system) VALUES('accounts.manage','Kelola akun',true);
INSERT INTO permissions(code,nama,is_system) VALUES('jabatan.manage','Master Jabatan',true);
INSERT INTO permissions(code,nama,is_system) VALUES('permissions.manage','Master Permission',true);
