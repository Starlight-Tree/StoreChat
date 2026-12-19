# API のイメージ。api・migrate・seed・batch・sources の 5 つを入れる（api のほかは、Cloud Run の Job で使う）。
FROM golang:1.26.10 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY cmd ./cmd
COPY internal ./internal
COPY migrations ./migrations
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/api ./cmd/migrate ./cmd/seed ./cmd/batch ./cmd/sources

# シェルも余計な道具もないイメージ。root 以外で動かす
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/api /out/migrate /out/seed /out/batch /out/sources /
EXPOSE 8080
ENTRYPOINT ["/api"]
