FROM golang:1.27-alpine AS build
WORKDIR /src/services/gateway
COPY gen/go /src/gen/go
COPY services/gateway/go.mod services/gateway/go.sum ./
RUN go mod download
COPY services/gateway/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/gateway ./cmd/gateway

FROM alpine:3.22
RUN adduser -D -H -u 10001 appuser
COPY --from=build /out/gateway /usr/local/bin/gateway
USER appuser
EXPOSE 18080
ENTRYPOINT ["/usr/local/bin/gateway"]
