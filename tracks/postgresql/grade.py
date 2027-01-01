import json
import sys

import psycopg


def grade(source, setup, check):
    connection = "host=/work dbname=postgres"
    with psycopg.connect(connection, user="grader", autocommit=True) as grader:
        grader.execute("CREATE ROLE learner LOGIN")
        grader.execute("CREATE SCHEMA exercise")
        grader.execute("REVOKE ALL ON SCHEMA public FROM PUBLIC")
        grader.execute("REVOKE TEMPORARY ON DATABASE postgres FROM PUBLIC")
        grader.execute("GRANT USAGE ON SCHEMA exercise TO learner")
        grader.execute("SET search_path TO exercise, pg_catalog")
        if setup:
            grader.execute(setup)
        grader.execute("GRANT SELECT ON ALL TABLES IN SCHEMA exercise TO learner")
        if check:
            grader.execute("GRANT CREATE ON SCHEMA exercise TO learner")

        try:
            with psycopg.connect(
                connection,
                user="learner",
                options="-c search_path=exercise,pg_catalog -c statement_timeout=2500",
            ) as learner:
                if not check:
                    learner.read_only = True
                with learner.cursor() as cursor:
                    cursor.execute(source, prepare=True)
                    if check:
                        learner.commit()
                    elif not cursor.description:
                        print("Return rows with a SELECT query.", file=sys.stderr)
                        return 10
                    else:
                        print(json.dumps(cursor.fetchall(), separators=(",", ":"), default=str))
        except psycopg.Error as error:
            print(str(error)[:1600], file=sys.stderr)
            return 10

        if check:
            grader.execute("SET search_path TO pg_catalog")
            rows = grader.execute(check).fetchall()
            print(json.dumps(rows, separators=(",", ":"), default=str))
    return 0


try:
    sys.exit(grade(sys.stdin.read(), sys.argv[3], sys.argv[4]))
except Exception as error:
    print(str(error)[:1600], file=sys.stderr)
    sys.exit(11)
