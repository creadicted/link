FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /link .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /link /link
VOLUME /data
EXPOSE 4700
# Settings are environment variables, so a service manager (TrueNAS, Compose) can set them
# at install time. Listing them: docker run IMAGE -h. Flags given after the image name win.
#   LINK_PORT           port inside the container (default 4700)
#   LINK_ALLOWED_HOSTS  names or IPs you open Link with besides localhost, such as nas.local,192.168.1.20
# Without LINK_ALLOWED_HOSTS, Link refuses requests that name any other host.
ENV LINK_HOST=0.0.0.0 LINK_DB=/data/link.db
ENTRYPOINT ["/link"]
# Distroless has no shell or curl, so Link checks itself: /link -healthcheck asks /api/health
# on the configured port (LINK_PORT) and exits non-zero if the server or database fails.
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD ["/link", "-healthcheck"]
