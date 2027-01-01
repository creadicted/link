# Install and run

## Program

```sh
go build -o link .        # Windows: go build -o link.exe .
./link
```

Open `http://localhost:4700`. Options: `-port 4700`, `-db path/to/link.db`. Without `-db` the database lives in your user configuration folder; the path is printed at start.

Link listens on 127.0.0.1 only and has no login. Any program on the computer can use it.

## Docker

An image is built on every push to `main` and published to GitHub Container Registry:

```sh
docker run -p 127.0.0.1:4700:4700 -v link-data:/data ghcr.io/creadicted/link:main
```

Publish the port to `127.0.0.1` as shown, because Link has no login.

## Backup

Stop Link and copy `link.db`.
