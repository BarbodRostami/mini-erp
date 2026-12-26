FROM golang:1.27-alpine AS build
WORKDIR /src/services/ledger
COPY gen/go /src/gen/go
COPY services/ledger/go.mod services/ledger/go.sum ./
RUN go mod download
COPY services/ledger/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ledger ./cmd/ledger

FROM alpine:3.22
RUN adduser -D -H -u 10001 appuser
COPY --from=build /out/ledger /usr/local/bin/ledger
USER appuser
EXPOSE 18081
ENTRYPOINT ["/usr/local/bin/ledger"]
