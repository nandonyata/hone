CREATE TABLE exercise.deliveries (
    zone text NOT NULL,
    status text NOT NULL,
    units integer NOT NULL
);

INSERT INTO exercise.deliveries VALUES ('quay', 'shipped', 3),
    ('quay', 'shipped', 4), ('ridge', 'shipped', 6);

GRANT CREATE ON SCHEMA exercise TO learner;
GRANT INSERT ON exercise.deliveries TO verifier;
GRANT learner TO verifier;
