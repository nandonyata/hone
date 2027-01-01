FROM debian:trixie-slim

RUN mkdir -p /etc/postgresql-common && printf 'create_main_cluster = false\n' > /etc/postgresql-common/createcluster.conf && \
    apt-get update && apt-get install -y --no-install-recommends postgresql-17 python3-psycopg && \
    rm -rf /var/lib/apt/lists/* && useradd --uid 10001 --user-group --no-create-home hone
ENV HOME=/work LC_ALL=C.UTF-8 PATH=/usr/lib/postgresql/17/bin:$PATH
COPY --chmod=0555 run.sh /opt/hone/run
COPY --chmod=0444 grade.py /opt/hone/grade.py
WORKDIR /work
ENTRYPOINT ["/opt/hone/run"]
