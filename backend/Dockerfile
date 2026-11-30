FROM golang:1.27-alpine AS builder

WORKDIR /src

RUN apk add --no-cache ca-certificates tzdata

COPY go.mod go.sum* ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

FROM alpine:3.21

WORKDIR /app
RUN apk add --no-cache ca-certificates tzdata wget && adduser -D -H -u 10001 appuser

COPY --from=builder /out/server /app/server

USER appuser
EXPOSE 8080

ENTRYPOINT ["/app/server"]
CMD ["serve"]
