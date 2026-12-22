# Container image published to GitHub Packages (ghcr.io/mohammedahmedhosein/claudeforge).
# Use it to add claudeforge to a CI image:  COPY --from=ghcr.io/mohammedahmedhosein/claudeforge:latest /usr/local/bin/claudeforge /usr/local/bin/
FROM alpine:3.21
RUN apk add --no-cache git ca-certificates && adduser -D -u 10001 forge
COPY claudeforge /usr/local/bin/claudeforge
USER forge
WORKDIR /work
ENTRYPOINT ["claudeforge"]
CMD ["--help"]
