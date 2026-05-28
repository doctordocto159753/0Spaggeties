FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/telebridge-node ./cmd/telebridge-node

FROM alpine:3.22
RUN addgroup -S telebridge && adduser -S telebridge -G telebridge && apk add --no-cache ca-certificates wget
WORKDIR /app
COPY --from=build /out/telebridge-node /app/telebridge-node
COPY deploy/telebridge/config.relay.example.yaml /app/config.yaml
USER telebridge
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s CMD wget -qO- http://127.0.0.1:8080/health >/dev/null || exit 1
ENTRYPOINT ["/app/telebridge-node","-config","/app/config.yaml"]
