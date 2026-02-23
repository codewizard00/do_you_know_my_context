-- 001_create_work_context.sql
-- Creates the core work_context table for storing engineering knowledge.

CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

CREATE TABLE IF NOT EXISTS work_context (
    id         UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    author     TEXT        NOT NULL,
    summary    TEXT        NOT NULL,
    details    TEXT        NOT NULL,
    tags       JSONB       NOT NULL DEFAULT '[]'::jsonb,
    files      JSONB       NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Index for recency queries
CREATE INDEX IF NOT EXISTS idx_work_context_created_at
    ON work_context (created_at DESC);

-- GIN index for tag-based filtering using JSONB containment
CREATE INDEX IF NOT EXISTS idx_work_context_tags
    ON work_context USING GIN (tags);

-- Index for author lookups
CREATE INDEX IF NOT EXISTS idx_work_context_author
    ON work_context (author);
