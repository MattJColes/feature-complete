# The binary is built on the host (CGO_ENABLED=0) by run.sh, so this image
# needs no base image pull and builds offline.
FROM scratch
COPY sampleapp /sampleapp
USER 65534:65534
EXPOSE 8080
ENTRYPOINT ["/sampleapp"]
