FROM golang:1.25-alpine AS build
WORKDIR /src
COPY services/connect/go.mod services/connect/go.sum ./
RUN go mod download
COPY services/connect/ ./
RUN CGO_ENABLED=0 go build -trimpath -o /out/connect ./cmd/connect

FROM alpine:3.22
RUN apk add --no-cache ca-certificates && addgroup -S connect && adduser -S -G connect connect \
    && mkdir -p /var/lib/metar-connect && chown connect:connect /var/lib/metar-connect && chmod 700 /var/lib/metar-connect
COPY --from=build /out/connect /usr/local/bin/metar-connect
USER connect
EXPOSE 8092
ENTRYPOINT ["metar-connect"]
