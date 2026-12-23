# Container image published to GitHub Packages (ghcr.io/mohammedahmedhosein/steelgate).
# Use it to add steelgate to a CI image:  COPY --from=ghcr.io/mohammedahmedhosein/steelgate:latest /usr/local/bin/steelgate /usr/local/bin/
FROM alpine:3.21
RUN apk add --no-cache git ca-certificates && adduser -D -u 10001 forge
COPY steelgate /usr/local/bin/steelgate
USER forge
WORKDIR /work
ENTRYPOINT ["steelgate"]
CMD ["--help"]
