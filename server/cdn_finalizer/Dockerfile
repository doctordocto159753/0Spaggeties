FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/cdn-finalizer ./server/cdn_finalizer/cmd/cdn-finalizer

FROM alpine:3.22
RUN addgroup -S falafel && adduser -S falafel -G falafel && apk add --no-cache ca-certificates wget
WORKDIR /app
COPY --from=build /out/cdn-finalizer /app/cdn-finalizer
COPY server/cdn_finalizer/config.example.yaml /app/config.yaml
USER falafel
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s CMD wget -qO- http://127.0.0.1:8080/health >/dev/null || exit 1
ENTRYPOINT ["/app/cdn-finalizer","-config","/app/config.yaml"]
