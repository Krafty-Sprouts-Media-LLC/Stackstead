FROM golang:1.26 AS build
WORKDIR /src
COPY . .
RUN go build -o /out/app .
EXPOSE 9999

FROM gcr.io/distroless/base
COPY --from=build /out/app /app
EXPOSE 8080/tcp
HEALTHCHECK --interval=10s CMD curl -f http://localhost:8080/health || exit 1
CMD ["/app"]
