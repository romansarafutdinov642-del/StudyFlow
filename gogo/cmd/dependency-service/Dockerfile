FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /service ./cmd/dependency-service

FROM alpine:3.23
COPY --from=build /service /app/service
USER 65534
EXPOSE 50052
ENTRYPOINT ["/app/service"]
