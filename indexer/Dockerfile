FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/indexer ./cmd/indexer

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
COPY --from=build /out/indexer /usr/local/bin/indexer
COPY migrations /opt/explorer/migrations
ENV INDEXER_MIGRATIONS_DIR=/opt/explorer/migrations
EXPOSE 7070
ENTRYPOINT ["/usr/local/bin/indexer"]
