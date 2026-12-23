/**
 * Postgres schema entrypoint - all DB table models for SQL generation.
 * Regenerate migration: yarn codegen (or yarn spec:generate)
 */
import "./enums.tsp";
import "./system.tsp";
import "./users.tsp";
import "./nodes.tsp";
import "./templates.tsp";
import "./groups.tsp";
import "./servers.tsp";
import "./tags.tsp";
import "./sftp.tsp";
import "./logs.tsp";
import "./jobs.tsp";
import "./client_health.tsp";
