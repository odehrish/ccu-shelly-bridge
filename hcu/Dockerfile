# Shelly-Plugin fuer die Homematic IP Home Control Unit (ARM64)
FROM alpine:3.22

WORKDIR /app
COPY shelly-plugin /app/shelly-plugin

# Meldungen schlafender Gen1-Sensoren (Aktions-URL)
EXPOSE 8588

ENTRYPOINT ["/app/shelly-plugin", "-config", "/data/config.json", "-hcu", "host.containers.internal:9001", "-token", "/TOKEN"]
