import json
import sys

import psycopg
from psycopg.pq import TransactionStatus


def print_rows(rows):
    print(json.dumps(rows, separators=(",", ":"), default=str))


def grade(source, mode, setup, check):
    mode = mode or ("ddl" if check else "query")
    if mode not in {"query", "ddl", "write", "script"} or bool(check) != (mode != "query"):
        raise ValueError("invalid SQL grading mode or missing verification query")

    connection = "host=/work dbname=postgres"
    with psycopg.connect(connection, user="grader", autocommit=True) as grader:
        grader.execute("CREATE ROLE learner LOGIN")
        grader.execute("CREATE ROLE verifier LOGIN NOINHERIT")
        grader.execute("CREATE SCHEMA exercise")
        grader.execute("REVOKE ALL ON SCHEMA public FROM PUBLIC")
        grader.execute("REVOKE TEMPORARY ON DATABASE postgres FROM PUBLIC")
        grader.execute("GRANT USAGE ON SCHEMA exercise TO learner, verifier")
        grader.execute("SET search_path TO exercise, pg_catalog")
        if setup:
            grader.execute(setup)
        grader.execute("GRANT SELECT ON ALL TABLES IN SCHEMA exercise TO learner")
        if mode == "ddl":
            grader.execute("GRANT CREATE ON SCHEMA exercise TO learner")

    try:
        script = mode == "script"
        with psycopg.connect(
            connection,
            user="learner",
            options="-c search_path=exercise,pg_catalog -c statement_timeout=2500",
            autocommit=script,
            cursor_factory=psycopg.ClientCursor if script else psycopg.Cursor,
        ) as learner:
            if mode == "query":
                learner.read_only = True
            with learner.cursor() as cursor:
                if script:
                    cursor.execute(source)
                    if learner.info.transaction_status != TransactionStatus.IDLE:
                        learner.rollback()
                        print("Finish the transaction before submitting.", file=sys.stderr)
                        return 10
                else:
                    cursor.execute(source, prepare=True)
                    if mode == "query":
                        if not cursor.description:
                            print("Return rows with a SELECT query.", file=sys.stderr)
                            return 10
                        print_rows(cursor.fetchall())
        if check:
            # Trusted checks may read learner-owned objects. Never execute them as a superuser.
            with psycopg.connect(
                connection,
                user="verifier",
                options="-c search_path=pg_catalog -c statement_timeout=2500",
                cursor_factory=psycopg.ClientCursor,
            ) as verifier:
                with verifier.cursor() as cursor:
                    cursor.execute(check)
                    while cursor.description is None and cursor.nextset():
                        pass
                    if cursor.description is None:
                        raise ValueError("verification query did not return rows")
                    print_rows(cursor.fetchall())
    except psycopg.Error as error:
        print(str(error)[:1600], file=sys.stderr)
        return 10
    return 0


try:
    sys.exit(grade(sys.stdin.read(), sys.argv[1], sys.argv[3], sys.argv[4]))
except Exception as error:
    print(str(error)[:1600], file=sys.stderr)
    sys.exit(11)
