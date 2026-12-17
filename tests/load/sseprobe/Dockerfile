# SSE probe for LT-02 and LT-10. Built by tests/load/compose.loadtest.yaml; not part of the go.work.
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod main.go ./
RUN GOWORK=off CGO_ENABLED=0 go build -trimpath -o /sseprobe .

FROM alpine:3.21
COPY --from=build /sseprobe /usr/local/bin/sseprobe
ENTRYPOINT ["sseprobe"]
