FROM golang:1.25.6 AS build
WORKDIR /app
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o deploycloudrun

FROM gcr.io/distroless/static-debian12
WORKDIR /app
COPY --from=build /app/deploycloudrun .
ENTRYPOINT ["./deploycloudrun"]
