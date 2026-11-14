FROM golang:1.23-alpine AS build

WORKDIR /app

COPY go.mod go.sum ./

RUN go mod download

COPY backend/ ./backend/
RUN CGO_ENABLED=0 go build -mod=readonly -o /server ./backend/cmd/server

FROM alpine:3.21

RUN apk add --no-cache ca-certificates
WORKDIR /app

COPY --from=build /server /app/server
COPY db/ /app/db/

ENV PORT=8080 MIGRATIONS_DIR=/app/db

EXPOSE 8080

CMD ["/app/server"]
