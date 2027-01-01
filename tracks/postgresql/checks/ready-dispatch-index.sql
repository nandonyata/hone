CREATE TABLE exercise.dispatch_jobs (
    id integer PRIMARY KEY,
    queue text NOT NULL,
    queued_at timestamp NOT NULL,
    state text NOT NULL
);

INSERT INTO exercise.dispatch_jobs (id, queue, queued_at, state)
SELECT n,
       CASE WHEN n % 2 = 0 THEN 'north' ELSE 'south' END,
       TIMESTAMP '2026-06-01 08:00' + n * INTERVAL '1 minute',
       CASE WHEN n % 25 = 0 THEN 'ready' ELSE 'done' END
FROM generate_series(1, 4000) AS n;

ANALYZE exercise.dispatch_jobs;
ALTER TABLE exercise.dispatch_jobs OWNER TO learner;
GRANT SELECT ON exercise.dispatch_jobs TO verifier;

CREATE SCHEMA judge;
GRANT USAGE ON SCHEMA judge TO verifier;

CREATE FUNCTION judge.dispatch_uses_ready_index(requested_state text)
RETURNS boolean LANGUAGE plpgsql
SET search_path TO pg_catalog
SET enable_seqscan TO off
SET enable_bitmapscan TO off
AS $$
DECLARE
    plan jsonb;
BEGIN
    EXECUTE format($query$
        EXPLAIN (FORMAT JSON, COSTS OFF)
        SELECT id FROM exercise.dispatch_jobs
        WHERE queue = 'north' AND state = %L
        ORDER BY queued_at, id LIMIT 10
    $query$, requested_state) INTO plan;
    RETURN jsonb_path_exists(plan, '$.**."Index Name" ? (@ == "ready_dispatch_idx")')
       AND NOT jsonb_path_exists(plan, '$.**."Node Type" ? (@ == "Sort" || @ == "Incremental Sort")');
END;
$$;
