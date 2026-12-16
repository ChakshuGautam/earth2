FROM golang:1.24 AS build
WORKDIR /src
COPY . .
RUN go build -o /out/earth2-api ./api/

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y ca-certificates && rm -rf /var/lib/apt/lists/*
COPY --from=build /out/earth2-api /usr/local/bin/earth2-api
ENV EARTH2_PACK_DIR=/data/world EARTH2_FIT_DIR=/data/fits
EXPOSE 8080
CMD ["earth2-api"]
