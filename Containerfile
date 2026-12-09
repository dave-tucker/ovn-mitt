FROM docker.io/library/golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY tools/pr_sample.html tools/pr_sample.html
COPY tools/branding/mitt-mark.svg tools/branding/mitt-mark.svg
RUN CGO_ENABLED=0 go build -o /dashboard .
FROM docker.io/library/python:3.13-slim
WORKDIR /app
COPY tools/pr_sample.py tools/pr_sample.py
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /dashboard /dashboard
COPY fixtures /fixtures
USER 65532
ENTRYPOINT ["/dashboard"]
