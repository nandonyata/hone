CREATE ROLE dock_east NOLOGIN;
CREATE ROLE dock_west NOLOGIN;
GRANT dock_east, dock_west TO verifier;
GRANT USAGE ON SCHEMA exercise TO dock_east, dock_west;

CREATE TABLE exercise.reports (
    id integer PRIMARY KEY,
    team_role name NOT NULL,
    detail text NOT NULL
);

INSERT INTO exercise.reports VALUES
    (1, 'dock_east', 'Crane due for inspection'),
    (2, 'dock_west', 'Pier light replaced'),
    (3, 'dock_west', 'Loading completed'),
    (4, 'dock_east', 'Hatch checked');

ALTER TABLE exercise.reports OWNER TO learner;
GRANT SELECT, UPDATE ON exercise.reports TO dock_east, dock_west;

CREATE SCHEMA judge;
GRANT USAGE ON SCHEMA judge TO dock_east;

CREATE FUNCTION judge.can_edit_without_reassigning()
RETURNS boolean LANGUAGE plpgsql SET search_path TO pg_catalog AS $$
BEGIN
    UPDATE exercise.reports SET detail = 'Inspection scheduled' WHERE id = 1;
    IF NOT FOUND THEN
        RETURN false;
    END IF;
    BEGIN
        -- A constant assignment without WHERE or RETURNING tests the write policy
        -- without also relying on a read policy to reject the new row.
        UPDATE exercise.reports SET team_role = 'dock_west';
        RETURN false;
    EXCEPTION WHEN insufficient_privilege THEN
        RETURN true;
    END;
END;
$$;
