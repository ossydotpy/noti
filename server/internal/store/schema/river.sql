CREATE TABLE river_job (
    id BIGINT NOT NULL,
    state TEXT NOT NULL,
    kind TEXT NOT NULL,
    args JSONB NOT NULL
);
