-- Database initialization script for PostgreSQL

-- Enable required extensions
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- Create indexes for performance (goose migrations create these; extras can go here)
-- Additional custom indexes can be added here

-- Set up default database settings
ALTER DATABASE aelion_dev SET timezone TO 'UTC';
