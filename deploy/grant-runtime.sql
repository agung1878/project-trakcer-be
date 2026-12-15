-- Reapply after every migration. Schema changes belong to tracker_migrator;
-- the runtime account receives data access without ownership or DDL privileges.
GRANT USAGE ON SCHEMA public TO tracker_app;
GRANT SELECT ON schema_migrations, raci_activities TO tracker_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON
    projects, people, stakeholders, project_members, stages, stage_assignees,
    project_stakeholders, raci_assignments TO tracker_app;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO tracker_app;
