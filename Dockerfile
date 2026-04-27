FROM golang:1.24-alpine AS builder

RUN apk add --no-cache ffmpeg

WORKDIR /app
COPY go.mod ./
RUN go mod download
COPY main.go ./
RUN CGO_ENABLED=0 GOOS=linux go build -o server .

# ----

FROM alpine:3.21

RUN apk add --no-cache ffmpeg

WORKDIR /app
COPY --from=builder /app/server .

EXPOSE 8080
CMD ["./server"]
