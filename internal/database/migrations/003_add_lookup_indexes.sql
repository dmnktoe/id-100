-- Migration: 003_add_lookup_indexes.sql
-- Description: Indexes for lookups that scanned whole tables

-- upload_logs is joined on contribution_id by the session upload list, the admin list and the
-- delete paths, and PostgreSQL scans it for the ON DELETE SET NULL of every deleted contribution.
CREATE INDEX IF NOT EXISTS idx_upload_logs_contribution_id ON upload_logs(contribution_id);

-- The city filter on the index page and the city statistics filter contributions by city.
CREATE INDEX IF NOT EXISTS idx_contributions_user_city ON contributions(user_city);
