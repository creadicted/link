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
# Publish only to this computer: docker run -p 127.0.0.1:4700:4700 -v link-data:/data IMAGE
ENTRYPOINT ["/link", "-host", "0.0.0.0", "-db", "/data/link.db"]
