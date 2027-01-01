FROM golang:1.26-bookworm

ENV GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off CGO_ENABLED=0 \
    GOCACHE=/opt/gocache GOMAXPROCS=2 GO111MODULE=off
RUN mkdir -p /opt/gocache && go build fmt bufio os strings strconv unicode unicode/utf8 sort slices maps math errors && \
    go test -run '^$' testing
ENV HOME=/work GOCACHE=/work/cache TMPDIR=/work
COPY --chmod=0555 run.sh /opt/hone/run
WORKDIR /work
ENTRYPOINT ["/opt/hone/run"]
