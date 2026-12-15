# The invoices test app: one static Go binary on an empty image, so the
# sandbox tests boot it without a package registry.
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod main.go ./
RUN CGO_ENABLED=0 go build -trimpath -o /out/invoices . && mkdir -p /out/data

FROM scratch
COPY --from=build /out/invoices /invoices
COPY --from=build --chown=65532:65532 /out/data /data
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/invoices"]
CMD ["serve"]
