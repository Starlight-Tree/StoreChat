# 偽の AI のイメージ。手元の Docker Compose で、Claude API のキーがないときに使う（本番には配備しない）。
FROM golang:1.26.10 AS build
WORKDIR /src
COPY main.go .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/fakeai main.go

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/fakeai /
ENV HOST=0.0.0.0 PORT=18099
EXPOSE 18099
ENTRYPOINT ["/fakeai"]
