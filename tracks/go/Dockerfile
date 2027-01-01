FROM golang:1.26-bookworm

ENV GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off CGO_ENABLED=0 \
    GOCACHE=/opt/gocache GOMAXPROCS=2 GO111MODULE=off
RUN mkdir -p /opt/gocache && go build fmt bufio os strings strconv unicode unicode/utf8 sort slices maps math errors encoding/json net/http/httptest testing/synctest && \
    go test -run '^$' testing
ENV GOMODCACHE=/opt/hone/modules
COPY gin/go.mod gin/go.sum /opt/hone/gin/
WORKDIR /opt/hone/gin
RUN GO111MODULE=on GOPROXY=https://proxy.golang.org GOSUMDB=sum.golang.org go mod download && \
    GO111MODULE=on go build -mod=readonly -tags=nomsgpack github.com/gin-gonic/gin
ENV HOME=/work GOCACHE=/work/cache TMPDIR=/work/tmp
COPY --chmod=0555 run.sh /opt/hone/run
WORKDIR /work
ENTRYPOINT ["/opt/hone/run"]
