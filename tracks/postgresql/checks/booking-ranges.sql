CREATE TABLE exercise.bookings (slot tsrange NOT NULL);
INSERT INTO exercise.bookings VALUES
    (tsrange('2026-06-03 09:00', '2026-06-03 11:00', '[)'));
ALTER TABLE exercise.bookings OWNER TO learner;
GRANT SELECT, INSERT ON exercise.bookings TO verifier;

CREATE SCHEMA judge;
GRANT USAGE ON SCHEMA judge TO verifier;

CREATE FUNCTION judge.accept_booking(requested_slot tsrange)
RETURNS boolean LANGUAGE plpgsql SET search_path TO pg_catalog AS $$
BEGIN
    INSERT INTO exercise.bookings VALUES (requested_slot);
    RETURN true;
EXCEPTION WHEN exclusion_violation THEN
    RETURN false;
END;
$$;
