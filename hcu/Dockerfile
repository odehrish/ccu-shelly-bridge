# Shelly-Plugin fuer die Homematic IP Home Control Unit (ARM64)
# Basis-Image von eQ-3 (wie in der Connect-API-Dokumentation und bei anderen HCU-Plugins)
FROM --platform=linux/arm64 ghcr.io/homematicip/alpine-node-simple:0.0.1

WORKDIR /app
COPY shelly-plugin /app/shelly-plugin

# Meldungen schlafender Gen1-Sensoren (Aktions-URL)
EXPOSE 8588

ENTRYPOINT ["/app/shelly-plugin", "-config", "/data/config.json", "-hcu", "host.containers.internal:9001", "-token", "/TOKEN"]
