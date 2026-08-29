FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/portfolio-api ./cmd/portfolio-api

FROM gcr.io/distroless/static-debian12
COPY --from=build /out/portfolio-api /portfolio-api
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/portfolio-api"]
