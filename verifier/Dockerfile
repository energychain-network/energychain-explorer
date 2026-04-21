FROM ethereum/solc:0.8.26 AS solc

FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/verifier ./cmd/verifier

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
COPY --from=solc /usr/bin/solc /usr/local/bin/solc
COPY --from=build /out/verifier /usr/local/bin/verifier
ENTRYPOINT ["/usr/local/bin/verifier"]
