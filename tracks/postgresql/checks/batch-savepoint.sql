CREATE TABLE exercise.batch_log (
    id integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    label text NOT NULL UNIQUE,
    committed_by xid8 NOT NULL DEFAULT pg_current_xact_id()
);

GRANT INSERT (label) ON exercise.batch_log TO learner;
GRANT SELECT ON exercise.batch_log TO verifier;
GRANT SELECT ON SEQUENCE exercise.batch_log_id_seq TO verifier;
