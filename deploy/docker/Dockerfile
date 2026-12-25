# Built in the folder of the package: docker compose -f docker/compose.yaml up -d --build
FROM alpine:3.21
COPY flint config.json docker/start.sh /app/
COPY public /app/public
RUN chmod 755 /app/flint /app/start.sh && mkdir /data && chown 10001:10001 /data
USER 10001:10001
WORKDIR /data
VOLUME /data
ENV HOST=0.0.0.0 PORT=5240 FLINT_CONFIG=/data/client/config.json FLINT_DB=/data/flint.sqlite FLINT_BACKUPS=/data/backups
EXPOSE 5240
HEALTHCHECK --interval=30s --timeout=10s --start-period=20s CMD ["/app/flint", "health"]
ENTRYPOINT ["/app/start.sh"]
