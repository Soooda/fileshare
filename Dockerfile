FROM golang:1.27-alpine AS build

WORKDIR /src
COPY go.mod ./
COPY *.go ./
RUN CGO_ENABLED=0 go test ./... \
    && CGO_ENABLED=0 go vet ./... \
    && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/fileshare .

FROM scratch AS bin
COPY --from=build /out/fileshare /fileshare

FROM scratch AS runtime
COPY --from=build /out/fileshare /fileshare
USER 65532:65532
ENTRYPOINT ["/fileshare"]
