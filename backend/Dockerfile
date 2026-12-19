# API のイメージ。api・migrate・seed・batch・sources・pos の 6 つを入れる（api のほかは、Cloud Run の Job と、模擬のレジのサービスで使う）。
FROM golang:1.26.10 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY cmd ./cmd
COPY internal ./internal
COPY migrations ./migrations
RUN mkdir -p /out/landing
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/api ./cmd/migrate ./cmd/seed ./cmd/batch ./cmd/sources ./cmd/pos

# シェルも余計な道具もないイメージ。root 以外で動かす
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/api /out/migrate /out/seed /out/batch /out/sources /out/pos /
# 手元の置き場（docker compose の共有のボリューム）。root 以外の利用者が書けるようにする
COPY --from=build --chown=nonroot:nonroot /out/landing /landing
EXPOSE 8080
ENTRYPOINT ["/api"]
