# Built from this folder. go.mod requires an ant release, which the build downloads
# from the module proxy, so nothing else needs to be checked out.
FROM golang:1.27-alpine AS build
WORKDIR /src
# The modules first, so a code change doesn't download them again.
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/server ./cmd/server \
 && CGO_ENABLED=0 go build -trimpath -o /out/migrate ./cmd/migrate

# Both binaries embed the migrations, so the image holds nothing else.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ /app/
EXPOSE 8080
ENTRYPOINT []
CMD ["/app/server"]
